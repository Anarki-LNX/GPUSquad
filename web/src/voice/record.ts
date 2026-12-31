// One recording. The microphone is only open between start and end, and the sound
// only lies in memory.
import { Ear, loudness, shown } from "./silence";
import tap from "./tap.js?url&no-inline";

/** The rate that the server wants. */
export const rate = 16000;

/** Why the microphone cannot work here, as key of a text. "" when nothing is known against it. */
export function obstacle(): string {
  if (!window.isSecureContext) return "voice.insecure";
  if (!navigator.mediaDevices?.getUserMedia || typeof AudioWorkletNode === "undefined") return "voice.oldBrowser";
  // The page was loaded while the module was still off. Then it stays without a microphone until it is loaded again.
  const policy = (document as { featurePolicy?: { allowsFeature(name: string): boolean } }).featurePolicy;
  return policy && !policy.allowsFeature("microphone") ? "voice.reload" : "";
}

/** The key of the text for what went wrong with the microphone. */
export function reasonOf(e: unknown): string {
  const name = e instanceof DOMException ? e.name : "";
  if (name === "NotAllowedError" || name === "SecurityError") return "voice.denied";
  if (name === "NotFoundError" || name === "OverconstrainedError") return "voice.noMicrophone";
  return "voice.microphoneBroken";
}

/** Numbers from -1 to 1 become whole ones of 16 bits, little endian. */
export function whole(sound: Float32Array): ArrayBuffer {
  const out = new DataView(new ArrayBuffer(sound.length * 2));
  sound.forEach((v, i) => out.setInt16(i * 2, Math.round(Math.min(1, Math.max(-1, v)) * 32767), true));
  return out.buffer;
}

async function convert(pieces: Float32Array[], from: number): Promise<ArrayBuffer> {
  const length = pieces.reduce((a, p) => a + p.length, 0);
  const away = new OfflineAudioContext(1, Math.max(1, Math.floor((length * rate) / from)), rate);
  const all = away.createBuffer(1, length, from);
  let at = 0;
  for (const p of pieces) { all.copyToChannel(p as Float32Array<ArrayBuffer>, 0, at); at += p.length; }
  const source = away.createBufferSource();
  source.buffer = all;
  source.connect(away.destination);
  source.start();
  return whole((await away.startRendering()).getChannelData(0));
}

export interface Recording {
  /** The sound, or null when nobody has said anything. Rejects when it was given up. */
  sound: Promise<ArrayBuffer | null>;
  /** Ends it now, as if the sentence were over. */
  finish: () => void;
}

/** Opens the microphone and records until silence, finish, the limit or an abort. */
export async function record(signal: AbortSignal, longest: number, onLevel: (level: number) => void): Promise<Recording> {
  const context = new AudioContext();
  void context.resume(); // still belongs to the click
  let stream: MediaStream | undefined;
  const close = () => { stream?.getTracks().forEach((track) => track.stop()); if (context.state !== "closed") void context.close(); };
  try {
    stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true, autoGainControl: true } });
    await context.audioWorklet.addModule(tap);
    signal.throwIfAborted();
  } catch (e) { close(); throw e; }
  const { sampleRate } = context;
  const source = context.createMediaStreamSource(stream);
  const node = new AudioWorkletNode(context, "tap", { numberOfOutputs: 0, channelCount: 1, channelCountMode: "explicit" });
  source.connect(node);
  const ear = new Ear(), pieces: Float32Array[] = [];
  let taken = 0;
  let finish = () => {};
  const sound = new Promise<ArrayBuffer | null>((ok, bad) => {
    let over = false;
    const end = (what: () => void) => { if (over) return; over = true; close(); onLevel(0); what(); };
    const keep = () => end(() => (pieces.length ? convert(pieces, sampleRate).then(ok, bad) : ok(null)));
    finish = keep;
    signal.addEventListener("abort", () => end(() => bad(signal.reason)), { once: true });
    // Pulled out, or taken away by the phone for a call.
    stream!.getAudioTracks()[0]?.addEventListener("ended", keep);
    node.port.onmessage = (e: MessageEvent<Float32Array>) => {
      if (over) return;
      pieces.push(e.data);
      taken += e.data.length;
      const level = loudness(e.data);
      onLevel(shown(level));
      const verdict = ear.hear(level, e.data.length / sampleRate);
      if (verdict === "nothing") end(() => ok(null));
      else if (verdict === "end" || taken >= longest * sampleRate) keep();
    };
  });
  return { sound, finish: () => finish() };
}
