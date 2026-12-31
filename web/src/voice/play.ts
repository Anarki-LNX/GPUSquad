// Plays an answer while it is still being made. The voice computes about as fast
// as it speaks, so a little is kept in hand before it begins.

const hold = 0.9; // seconds in hand before the first word, gaps were up to 0.7
const piece = 0.2; // seconds that are put together, many tiny ones would crackle

/** Little endian numbers of 16 bits from pieces that may end in the middle of one. */
export class Numbers {
  private odd: number | null = null;

  read(bytes: Uint8Array): Float32Array<ArrayBuffer> {
    const all = this.odd === null ? bytes : new Uint8Array([this.odd, ...bytes]);
    const count = all.length >> 1;
    this.odd = all.length % 2 ? all[all.length - 1]! : null;
    const view = new DataView(all.buffer, all.byteOffset);
    return Float32Array.from({ length: count }, (_, i) => view.getInt16(i * 2, true) / 32768);
  }
}

export interface Speaker {
  /** Plays a whole answer. Returns false when there was nothing to speak. */
  play: (response: Response, signal: AbortSignal, onStart: () => void) => Promise<boolean>;
  /** How loud it is right now, as waves from -1 to 1. */
  look: (into: Float32Array<ArrayBuffer>) => void;
  close: () => void;
}

/** Has to be called from a click, otherwise browsers keep it silent. */
export function openSpeaker(rate: number): Speaker {
  const context = new AudioContext({ sampleRate: rate });
  const eye = context.createAnalyser();
  eye.fftSize = 1024;
  eye.connect(context.destination);
  void context.resume();

  const play: Speaker["play"] = async (response, signal, onStart) => {
    const reader = response.body!.getReader(), numbers = new Numbers();
    const playing = new Set<AudioBufferSourceNode>();
    let waiting: Float32Array<ArrayBuffer>[] = [], have = 0, until = 0, begun = false;
    const put = () => {
      if (!have) return;
      const buffer = context.createBuffer(1, have, rate);
      let at = 0;
      for (const w of waiting) { buffer.copyToChannel(w, 0, at); at += w.length; }
      waiting = [];
      have = 0;
      const node = context.createBufferSource();
      node.buffer = buffer;
      node.connect(eye);
      playing.add(node);
      node.onended = () => playing.delete(node);
      until = Math.max(until, context.currentTime + 0.03);
      node.start(until);
      until += buffer.duration;
      if (!begun) { begun = true; onStart(); }
    };
    const silence = () => { playing.forEach((n) => { n.onended = null; n.stop(); }); playing.clear(); void reader.cancel().catch(() => {}); };
    signal.addEventListener("abort", silence, { once: true });
    try {
      for (;;) {
        const { done, value } = await reader.read();
        signal.throwIfAborted();
        if (done) break;
        const next = numbers.read(value);
        waiting.push(next);
        have += next.length;
        // After a gap it waits again until enough is in hand.
        if (have >= rate * (until > context.currentTime ? piece : hold)) put();
      }
      put();
      while (context.currentTime < until) {
        await new Promise((r) => setTimeout(r, 40));
        signal.throwIfAborted();
      }
      return begun;
    } catch (e) {
      silence();
      throw e;
    } finally {
      signal.removeEventListener("abort", silence);
    }
  };
  return { play, look: (into) => eye.getFloatTimeDomainData(into), close: () => { if (context.state !== "closed") void context.close(); } };
}
