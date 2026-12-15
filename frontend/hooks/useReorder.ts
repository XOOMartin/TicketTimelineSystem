import { DragEvent, useState } from 'react'

// Drag-and-drop reordering of a list: spread dragProps(i) on each item and
// handleProps(i) on its grip. Only the grip starts a drag, so text in the
// item's fields can still be selected with the mouse. onMove(from, to) gets
// the item's old and new places. The arrow buttons beside each item do the
// same from the keyboard.
export default function useReorder(onMove: (from: number, to: number) => void) {
  const [dragging, setDragging] = useState<number | null>(null)
  const [over, setOver] = useState<number | null>(null)
  // The item whose grip is held down: it can be dragged
  const [armed, setArmed] = useState<number | null>(null)

  const end = () => {
    setDragging(null)
    setOver(null)
    setArmed(null)
  }

  const handleProps = (index: number) => ({
    onPointerDown: () => setArmed(index),
    onPointerUp: () => setArmed(null),
  })

  const dragProps = (index: number) => ({
    draggable: armed === index,
    onDragStart: (e: DragEvent) => {
      e.dataTransfer.effectAllowed = 'move'
      // Firefox drags only with some data set
      e.dataTransfer.setData('text/plain', String(index))
      setDragging(index)
    },
    onDragOver: (e: DragEvent) => {
      if (dragging === null) return
      e.preventDefault()
      e.dataTransfer.dropEffect = 'move'
      if (over !== index) setOver(index)
    },
    onDrop: (e: DragEvent) => {
      e.preventDefault()
      if (dragging !== null && dragging !== index) onMove(dragging, index)
      end()
    },
    onDragEnd: end,
  })

  return { dragProps, handleProps, dragging, over }
}

// The list with the item at from moved to to
export function moved<T>(list: T[], from: number, to: number): T[] {
  if (from === to || from < 0 || to < 0 || from >= list.length || to >= list.length) return list
  const next = [...list]
  const [item] = next.splice(from, 1)
  next.splice(to, 0, item)
  return next
}
