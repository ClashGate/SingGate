export function RecordMark({ login = false }: { login?: boolean }) {
  return (
    <div className={login ? 'sky-music-box' : 'sg-record'} aria-hidden="true">
      <img src="/brand/singgate.svg?record3" alt="" width={login ? 80 : 42} height={login ? 80 : 42} />
      {['♪', '♫', '♩', '♪', '♫'].map((note, i) => (
        <span key={i} style={{ animationDelay: `-${i * 1.1}s` }}>{note}</span>
      ))}
    </div>
  )
}
