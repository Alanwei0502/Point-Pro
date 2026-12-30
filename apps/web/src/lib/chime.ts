const STORAGE_KEY = "kitchen-sound";

export function soundPreferred(): boolean {
  try {
    return localStorage.getItem(STORAGE_KEY) === "on";
  } catch {
    return false;
  }
}

export function preferSound(on: boolean) {
  try {
    localStorage.setItem(STORAGE_KEY, on ? "on" : "off");
  } catch {}
}

// 新訂單的提示音。用程式產生，不用下載音檔，斷線時也能響。
// 瀏覽器規定要有人碰過畫面才能出聲，所以 unlock 要在點擊的當下呼叫。
export function createChime(onReady: (ready: boolean) => void) {
  const context = new AudioContext();
  context.addEventListener("statechange", () => onReady(context.state === "running"));
  onReady(context.state === "running");
  return {
    unlock: () => void context.resume(),
    ring() {
      // 高低兩聲，在抽油煙機的低頻噪音裡比較聽得到。
      [880, 1320].forEach((frequency, i) => {
        const at = context.currentTime + i * 0.18;
        const oscillator = new OscillatorNode(context, { frequency, type: "triangle" });
        const gain = new GainNode(context, { gain: 0 });
        gain.gain.setValueAtTime(0.6, at);
        gain.gain.exponentialRampToValueAtTime(0.001, at + 0.5);
        oscillator.connect(gain).connect(context.destination);
        oscillator.start(at);
        oscillator.stop(at + 0.5);
      });
    },
    close: () => void context.close(),
  };
}
