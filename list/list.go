package list

import (
	"errors"
	"sync"
)

type List[T any] struct {
	lock sync.Mutex

	maxCap int

	chunks []*[chunkCap]T

	readPos  int // reading pos in the first chunk
	writePos int // writing pos in the last chunk
}

const (
	chunkCap = 100
)

var ErrMaxListSize = errors.New("max list size exceeded (maxCap)")

func New[T any](maxCap int) *List[T] {
	l := List[T]{
		maxCap: (maxCap + chunkCap - 1) / chunkCap,
	}

	return &l
}

func (l *List[T]) Push(item T) error {
	l.lock.Lock()
	defer l.lock.Unlock()

	if (len(l.chunks) == 0) || (l.writePos == chunkCap) {
		if len(l.chunks) >= l.maxCap {
			return ErrMaxListSize
		}

		l.appendChunk()
		l.writePos = 0
	}

	l.chunks[len(l.chunks)-1][l.writePos] = item
	l.writePos++

	return nil
}

func (l *List[T]) Pop() (T, bool) { //nolint:ireturn //cause: generics
	l.lock.Lock()
	defer l.lock.Unlock()

	var zero T

	// no chunks - no elements
	if len(l.chunks) == 0 {
		return zero, false
	}

	item := l.chunks[0][l.readPos]
	l.readPos++

	l.removeFirstElem()

	return item, true
}

func (l *List[T]) removeFirstElem() {
	if len(l.chunks) == 1 {
		// single chunk - elements in range [readPos,writePos)
		if l.readPos == l.writePos {
			// if the last element was read - reset all state
			l.clean()
		}
	} else {
		// multiple chunks - at least one element in the first (0th) chunk in range [readPos,chunkCap)
		if l.readPos == chunkCap {
			// if the last element in a chunk was read - drop this chunk
			l.dropFirstChunk()
			l.readPos = 0
		}
	}
}

func (l *List[T]) Clean() {
	l.lock.Lock()
	defer l.lock.Unlock()

	l.clean()
}

func (l *List[T]) clean() {
	l.chunks = l.chunks[:0]
	l.writePos = 0
	l.readPos = 0
}

func (l *List[T]) Len() int {
	l.lock.Lock()
	defer l.lock.Unlock()

	switch len(l.chunks) {
	case 0:
		// no chunks - no elements
		return 0
	case 1:
		// single chunk - elements in range [readPos,writePos)
		return l.writePos - l.readPos
	default:
		const partiallyFilledChunksCount = 2 // first + last

		fullChunksCount := max(0, len(l.chunks)-partiallyFilledChunksCount)

		return (chunkCap - l.readPos) + (chunkCap * fullChunksCount) + l.writePos
	}
}

func (l *List[T]) appendChunk() {
	l.chunks = append(l.chunks, new([chunkCap]T))
}

func (l *List[T]) dropFirstChunk() {
	copy(l.chunks[0:], l.chunks[1:])
	l.chunks = l.chunks[:len(l.chunks)-1]
}
