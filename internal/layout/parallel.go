package layout

import (
	"image"
	"io"
	"runtime"
	"sync"
)

// writeParallel renders n frames of w x h with render (which must draw the
// whole frame i into dst) on every CPU, and writes them to out in order.
func writeParallel(out io.Writer, n, w, h int, render func(dst *image.RGBA, i int)) error {
	workers := runtime.NumCPU()
	inflight := make(chan struct{}, 2*workers) // bounds memory: frames rendered but not yet written
	done := make(chan struct{})
	defer close(done)

	pool := sync.Pool{New: func() any { return image.NewRGBA(image.Rect(0, 0, w, h)) }}
	slots := make([]chan *image.RGBA, n)
	for i := range slots {
		slots[i] = make(chan *image.RGBA, 1)
	}

	go func() {
		for i := range n {
			select {
			case inflight <- struct{}{}:
			case <-done:
				return
			}
			go func() {
				buf := pool.Get().(*image.RGBA) // the pool only ever holds *image.RGBA
				render(buf, i)
				slots[i] <- buf
			}()
		}
	}()

	for i := range n {
		buf := <-slots[i]
		_, err := out.Write(buf.Pix)
		pool.Put(buf)
		<-inflight
		if err != nil {
			return err
		}
	}
	return nil
}
