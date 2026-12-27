// 提示音交給 WebAudio 預先排程，視窗在背景時也能準時響。
let context: AudioContext | undefined

/** 必須在使用者操作時呼叫一次，瀏覽器才允許播放。 */
export function unlockSound() {
  try {
    context ??= new AudioContext()
    context.resume().catch(() => {})
  } catch {
    // 沒有音訊裝置時照常練習，只是沒有聲音
  }
}

/** 在 delay 毫秒後響一聲，回傳取消函式。 */
export function scheduleChime(delay: number, frequency = 640): () => void {
  if (!context) return () => {}
  const start = context.currentTime + Math.max(0, delay) / 1000
  const tone = context.createOscillator()
  const volume = context.createGain()
  tone.frequency.value = frequency
  volume.gain.setValueAtTime(.001, start)
  volume.gain.exponentialRampToValueAtTime(.095, start + .018)
  volume.gain.exponentialRampToValueAtTime(.001, start + 1.5)
  tone.connect(volume).connect(context.destination)
  tone.start(start)
  tone.stop(start + 1.6)
  return () => {
    tone.onended = null
    tone.disconnect()
  }
}
