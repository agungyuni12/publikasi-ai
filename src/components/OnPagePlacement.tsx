import { useEffect, useRef, useState } from 'react'
import { Check, Minus, Plus, RotateCcw, X } from 'lucide-react'

type OnPagePlacementProps = {
  sourceUrl: string
  frameWidth: number
  frameHeight: number
  scale: number
  offsetX: number
  offsetY: number
  saving: boolean
  onScaleChange: (scale: number) => void
  onOffsetChange: (x: number, y: number) => void
  onSave: () => void
  onCancel: () => void
}

export default function OnPagePlacement({
  sourceUrl,
  frameWidth,
  frameHeight,
  scale,
  offsetX,
  offsetY,
  saving,
  onScaleChange,
  onOffsetChange,
  onSave,
  onCancel,
}: OnPagePlacementProps) {
  const overlayRef = useRef<HTMLDivElement>(null)
  const dragRef = useRef<{ x: number; y: number; ox: number; oy: number } | null>(null)
  const [rect, setRect] = useState({ width: 0, height: 0 })
  const [source, setSource] = useState({ width: 0, height: 0 })

  useEffect(() => {
    const element = overlayRef.current
    if (!element) return
    const update = () => {
      const bounds = element.getBoundingClientRect()
      setRect({ width: bounds.width, height: bounds.height })
    }
    update()
    const observer = new ResizeObserver(update)
    observer.observe(element)
    return () => observer.disconnect()
  }, [])

  if (frameWidth <= 0 || frameHeight <= 0) return null

  const pxPerPoint = rect.width > 0 ? rect.width / frameWidth : 1
  const aspect = source.width > 0 && source.height > 0 ? source.width / source.height : 1
  let fitW = frameWidth
  let fitH = fitW / aspect
  if (fitH > frameHeight) {
    fitH = frameHeight
    fitW = frameHeight * aspect
  }
  const drawW = fitW * scale * pxPerPoint
  const drawH = fitH * scale * pxPerPoint
  const drawX = ((frameWidth - fitW * scale) / 2 + offsetX) * pxPerPoint
  const drawY = ((frameHeight - fitH * scale) / 2 + offsetY) * pxPerPoint

  function zoom(delta: number) {
    onScaleChange(Math.min(2.5, Math.max(0.5, Math.round((scale + delta) * 10) / 10)))
  }

  function handlePointerDown(event: React.PointerEvent<HTMLDivElement>) {
    if ((event.target as HTMLElement).closest('.onpage-toolbar')) return
    event.currentTarget.setPointerCapture(event.pointerId)
    dragRef.current = { x: event.clientX, y: event.clientY, ox: offsetX, oy: offsetY }
  }

  function handlePointerMove(event: React.PointerEvent<HTMLDivElement>) {
    if (!dragRef.current || pxPerPoint <= 0) return
    const dx = (event.clientX - dragRef.current.x) / pxPerPoint
    const dy = (event.clientY - dragRef.current.y) / pxPerPoint
    onOffsetChange(Math.round(dragRef.current.ox + dx), Math.round(dragRef.current.oy + dy))
  }

  function handlePointerUp(event: React.PointerEvent<HTMLDivElement>) {
    dragRef.current = null
    if (event.currentTarget.hasPointerCapture(event.pointerId)) {
      event.currentTarget.releasePointerCapture(event.pointerId)
    }
  }

  return (
    <div
      ref={overlayRef}
      className="onpage-placement"
      onPointerDown={handlePointerDown}
      onPointerMove={handlePointerMove}
      onPointerUp={handlePointerUp}
      onPointerCancel={handlePointerUp}
    >
      <img
        src={sourceUrl}
        alt="Atur gambar di halaman"
        draggable={false}
        onLoad={(event) => setSource({ width: event.currentTarget.naturalWidth, height: event.currentTarget.naturalHeight })}
        style={{ left: drawX, top: drawY, width: drawW, height: drawH }}
      />
      <div className="onpage-toolbar" onPointerDown={(event) => event.stopPropagation()}>
        <span>Geser gambar di halaman</span>
        <div>
          <button type="button" onClick={() => zoom(-0.1)} aria-label="Perkecil"><Minus size={12} /></button>
          <b>{Math.round(scale * 100)}%</b>
          <button type="button" onClick={() => zoom(0.1)} aria-label="Perbesar"><Plus size={12} /></button>
          <button type="button" onClick={() => { onScaleChange(1); onOffsetChange(0, 0) }} aria-label="Reset"><RotateCcw size={12} /></button>
          <button type="button" className="onpage-save" onClick={onSave} disabled={saving}>{saving ? '…' : <><Check size={12} /> Simpan</>}</button>
          <button type="button" onClick={onCancel} disabled={saving} aria-label="Batal"><X size={12} /></button>
        </div>
      </div>
    </div>
  )
}
