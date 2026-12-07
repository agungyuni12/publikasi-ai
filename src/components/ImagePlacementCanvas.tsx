import { useRef, useState } from 'react'
import { Minus, Plus, RotateCcw } from 'lucide-react'

type ImagePlacementCanvasProps = {
  sourceUrl: string
  frameWidth: number
  frameHeight: number
  scale: number
  offsetX: number
  offsetY: number
  onScaleChange: (scale: number) => void
  onOffsetChange: (x: number, y: number) => void
}

export default function ImagePlacementCanvas({
  sourceUrl,
  frameWidth,
  frameHeight,
  scale,
  offsetX,
  offsetY,
  onScaleChange,
  onOffsetChange,
}: ImagePlacementCanvasProps) {
  const [source, setSource] = useState({ width: 0, height: 0 })
  const dragRef = useRef<{ x: number; y: number; ox: number; oy: number } | null>(null)

  if (frameWidth <= 0 || frameHeight <= 0) return null

  const canvasWidth = 320
  const pxPerPoint = canvasWidth / frameWidth
  const canvasHeight = Math.max(140, Math.round(frameHeight * pxPerPoint))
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
    event.currentTarget.setPointerCapture(event.pointerId)
    dragRef.current = { x: event.clientX, y: event.clientY, ox: offsetX, oy: offsetY }
  }

  function handlePointerMove(event: React.PointerEvent<HTMLDivElement>) {
    if (!dragRef.current) return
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
    <div className="image-canvas-editor">
      <div className="image-canvas-tools">
        <span>Geser gambar langsung di bingkai</span>
        <div>
          <button type="button" onClick={() => zoom(-0.1)} aria-label="Perkecil"><Minus size={12} /></button>
          <b>{Math.round(scale * 100)}%</b>
          <button type="button" onClick={() => zoom(0.1)} aria-label="Perbesar"><Plus size={12} /></button>
          <button type="button" onClick={() => { onScaleChange(1); onOffsetChange(0, 0) }} aria-label="Reset posisi"><RotateCcw size={12} /></button>
        </div>
      </div>
      <div
        className="image-canvas"
        style={{ width: canvasWidth, height: canvasHeight }}
        onPointerDown={handlePointerDown}
        onPointerMove={handlePointerMove}
        onPointerUp={handlePointerUp}
        onPointerCancel={handlePointerUp}
      >
        <img
          src={sourceUrl}
          alt="Sumber gambar"
          draggable={false}
          onLoad={(event) => setSource({ width: event.currentTarget.naturalWidth, height: event.currentTarget.naturalHeight })}
          style={{ left: drawX, top: drawY, width: drawW, height: drawH }}
        />
        <div className="image-canvas-outline" />
      </div>
      <small className="image-canvas-hint">Bingkai adalah area yang tampil di template. Tarik gambar untuk menggeser, gunakan +/− untuk zoom.</small>
    </div>
  )
}
