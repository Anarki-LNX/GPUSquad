// Runs beside the page and hands over what the microphone gives, about 40 times
// a second. It is a file of its own because the browser wants it that way.
class Tap extends AudioWorkletProcessor {
  constructor() {
    super();
    this.size = Math.round(sampleRate / 40);
    this.piece = new Float32Array(this.size);
    this.at = 0;
  }

  process([input]) {
    for (const v of input[0] ?? []) {
      this.piece[this.at++] = v;
      if (this.at === this.size) {
        this.port.postMessage(this.piece);
        this.piece = new Float32Array(this.size);
        this.at = 0;
      }
    }
    return true;
  }
}
registerProcessor("tap", Tap);
