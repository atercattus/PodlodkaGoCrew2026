package list

import (
	"fmt"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

func Test_List_New_capacity(t *testing.T) {
	t.Parallel()

	t.Run("big_cap", func(t *testing.T) {
		t.Parallel()

		l := New[int](100_000)
		for i := range 1000 {
			require.NoError(t, l.Push(i))
		}
	})

	t.Run("small_cap", func(t *testing.T) {
		t.Parallel()

		l := New[int](100)

		var err error
		for i := range 1000 {
			err = l.Push(i)
			if err != nil {
				break
			}
		}

		require.ErrorIs(t, err, ErrMaxListSize)
	})
}

func Test_List_Push(t *testing.T) {
	t.Parallel()

	l := New[int](100_000)

	require.Empty(t, l.chunks)
	require.Zero(t, l.writePos)

	_ = l.Push(1)
	require.Len(t, l.chunks, 1)
	require.Equal(t, 1, l.writePos)
	require.Equal(t, 1, l.chunks[0][0])

	// fill next 300 elements by sequence 2, 3, 4, ... 301
	for i := range 3 * chunkCap {
		_ = l.Push(i + 2)
	}

	// now we have sequence [1, 2, 3, ... 100], [101, ... 200], [201, ... 300], [301, 0, 0, ...] in 4 chunks

	require.Len(t, l.chunks, 4)
	require.Equal(t, 1, l.writePos) // write pos is in second element of 4th chunk

	// check all values which were set
	idx := 1

	for _, chunk := range l.chunks {
		for _, v := range chunk {
			require.Equal(t, idx, v)

			if idx == 3*chunkCap+1 { // 301st element is the last
				return
			}

			idx++
		}
	}
}

func Test_List_Pop(t *testing.T) {
	t.Parallel()

	t.Run("single_at_once", func(t *testing.T) {
		t.Parallel()

		l := New[int](100_000)

		// add a single element
		v, ok := l.Pop()
		require.False(t, ok)
		require.Zero(t, v)

		// get the element
		_ = l.Push(1)
		v, ok = l.Pop()
		require.True(t, ok)
		require.Equal(t, 1, v)

		// read again from empty list
		v, ok = l.Pop()
		require.False(t, ok)
		require.Zero(t, v)
	})

	t.Run("multiple_at_once", func(t *testing.T) {
		t.Parallel()

		l := New[int](100_000)

		// counts are not a multiple of the chunk capacity
		for _, count := range [...]int{10, 142, 2026, 9090} {
			// add multiple elements
			for v := range count {
				_ = l.Push(v)
			}

			// read all of them back
			for i := range count {
				v, ok := l.Pop()
				require.True(t, ok)
				require.Equal(t, i, v)
			}
		}
	})

	t.Run("multiple_by_parts", func(t *testing.T) {
		t.Parallel()

		l := New[int](100_000)

		// step 1: add some elements

		for v := range 80 {
			_ = l.Push(v)
		}

		// chunks: [0, ... 79, 0, ...]
		require.Equal(t, 0, l.readPos)
		require.Equal(t, 80, l.writePos)

		// step 2: read half of elements

		const readCnt = 40

		for range readCnt {
			_, ok := l.Pop()
			require.True(t, ok)
		}

		// chunks: [0, ... 79, 0, ...]
		require.Equal(t, readCnt, l.readPos)
		require.Equal(t, 80, l.writePos)

		// step 3: add more elements (second chunk will be allocated)

		for v := range 80 {
			_ = l.Push(80 + v)
		}

		// chunks: [0, ... 99], [100, ... 159, 0, ...]
		require.Equal(t, readCnt, l.readPos)
		require.Equal(t, 60, l.writePos) // 160 % 100 (chunkCap) = write pos is 60 inside second chunk

		// step 4: add yet more elements (4 more chunks will be allocated)

		for v := range 410 {
			_ = l.Push(160 + v)
		}

		// chunks: [0, ... 99], [100, ... 199], [200, .. 299], [300, ... 399], [400, ... 499], [500, ... 569, 0, ...]
		require.Equal(t, readCnt, l.readPos)
		require.Equal(t, 70, l.writePos) // (160+410) % 100 = 570 % 100 = 70

		// step 5: read all elements (clean this list)

		for i := range 530 {
			v, ok := l.Pop()
			require.True(t, ok)
			require.Equal(t, i+readCnt, v)
		}

		require.Zero(t, l.readPos)
		require.Zero(t, l.writePos)
		require.Empty(t, l.chunks)
	})
}

func Test_List_Push_and_Pop_simultaneously(t *testing.T) {
	t.Parallel()

	const (
		pusherCount    = 100
		poperCount     = 100
		iterationCount = 10_000
	)

	require.NotPanics(t, func() {
		l := New[int](pusherCount * iterationCount * 2) // w/o overflows in this test

		var wg sync.WaitGroup

		for range pusherCount {
			wg.Go(func() {
				for i := range iterationCount {
					_ = l.Push(i)
				}
			})
		}

		for range poperCount {
			wg.Go(func() {
				for range iterationCount {
					_, _ = l.Pop()
				}
			})
		}

		wg.Wait()
	})
}

func Test_List_Clean(t *testing.T) {
	t.Parallel()

	l := New[int](100_000)
	require.Zero(t, l.readPos)
	require.Zero(t, l.writePos)
	require.Empty(t, l.chunks)

	l.Clean()
	require.Zero(t, l.readPos)
	require.Zero(t, l.writePos)
	require.Empty(t, l.chunks)

	for v := range 142 {
		_ = l.Push(v)
	}

	require.Len(t, l.chunks, 2) // 100+42 elements in the list

	l.Clean()
	require.Zero(t, l.readPos)
	require.Zero(t, l.writePos)
	require.Empty(t, l.chunks)
}

func Test_List_Len(t *testing.T) {
	t.Parallel()

	l := New[int](100_000)

	require.Zero(t, l.Len())

	// count is not a multiple of the chunk capacity
	const writeCnt = 920

	for v := range writeCnt {
		_ = l.Push(v)
		require.Equal(t, v+1, l.Len())
	}

	require.Equal(t, 0, l.readPos)
	l.Pop()
	require.Equal(t, 1, l.readPos)
	require.Equal(t, writeCnt-1, l.Len())

	for l.Len() > 0 {
		l.Pop()
	}

	require.Zero(t, l.Len())
}

// Example_how_to is just an example of how this can be used.
// The implementation depends on the external system and is not part of the List.
func Example_how_to() {
	const maxCap = 10

	l := New[int](maxCap)

	var (
		wg sync.WaitGroup

		// next element in the queue
		queue = make(chan int)

		// notifying the reader of a new element in the queue
		queuePushNotify = make(chan struct{}, 1)

		// can be omitted for eternal queues
		isClosed = make(chan struct{})

		wSum, rSum int // just for example
	)

	// moves an element from the List to the unbuffered channel
	wg.Go(func() {
		defer close(queue)

		for {
			elem, ok := l.Pop()
			if !ok {
				// queue is empty

				// wait for new element
				select {
				case _, ok := <-queuePushNotify:
					if !ok {
						// pubsub is closed
						return
					}
				}

				continue
			}

		writeLoop:
			for {
				select {
				case <-isClosed:
					// pubsub is closed
					return
				case queue <- elem:
					break writeLoop
				}
			}
		}
	})

	// adds new elements to the queue
	wg.Go(func() {
		defer close(queuePushNotify)

		for i := range maxCap {
			_ = l.Push(i)
			wSum += i

			select {
			case queuePushNotify <- struct{}{}:
			default:
			}
		}
	})

	// reads the queue
	wg.Go(func() {
		for i := range queue {
			rSum += i
			if rSum == 45 { // 0+1+...+9 = (0+9)/2*10 = 45
				close(isClosed)
				break
			}
		}
	})

	wg.Wait()

	fmt.Println(rSum, wSum)

	// Output: 45 45
}
