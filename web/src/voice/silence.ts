// Finds the end of a sentence by loudness alone. Fans and streets are never
// silent, so everything is compared with the quietest moment of the last seconds.

/** Loudness in decibels below the loudest possible. */
export function loudness(piece: Float32Array): number {
  let sum = 0;
  for (const v of piece) sum += v * v;
  return sum === 0 ? -100 : Math.max(-100, 10 * Math.log10(sum / piece.length));
}

/** From 0 to 1, for showing. */
export const shown = (level: number) => Math.min(1, Math.max(0, (level + 58) / 42));

const windowOf = 3; // seconds in which the quietest moment is looked for
const patience = 8; // seconds until somebody has to say something
const rest = 1; // seconds of silence that end a sentence
const least = 0.2; // seconds of voice that are more than a knock on the table

export type Verdict = "wait" | "speaks" | "end" | "nothing";

/** Listens to one recording. */
export class Ear {
  private past: { level: number; seconds: number }[] = [];
  private smooth = -100;
  private time = 0;
  private voice = 0;
  private quiet = 0;

  hear(level: number, seconds: number): Verdict {
    this.smooth = this.time === 0 ? level : this.smooth + (level - this.smooth) * 0.5;
    this.time += seconds;
    this.past.push({ level: this.smooth, seconds });
    let kept = this.past.reduce((a, p) => a + p.seconds, 0);
    while (kept > windowOf) kept -= this.past.shift()!.seconds;
    const floor = Math.min(-32, Math.max(-72, Math.min(...this.past.map((p) => p.level))));
    const speaks = this.voice >= least;
    if (this.smooth > Math.max(floor + (speaks ? 7 : 10), -55)) {
      this.voice += seconds;
      this.quiet = 0;
    } else {
      this.quiet += seconds;
      if (!speaks && this.quiet > 0.4) this.voice = 0;
    }
    if (this.voice >= least) return this.quiet >= rest ? "end" : "speaks";
    return this.time >= patience ? "nothing" : "wait";
  }
}
