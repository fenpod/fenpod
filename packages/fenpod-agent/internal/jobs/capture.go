package jobs

import "bytes"

const maxJobCaptureBytes = 4 << 20 // 4 MiB per stream

type cappedBuffer struct {
	buf       bytes.Buffer
	max       int
	truncated bool
}

func newCappedBuffer(max int) *cappedBuffer {
	if max <= 0 {
		max = maxJobCaptureBytes
	}
	return &cappedBuffer{max: max}
}

func (c *cappedBuffer) Write(p []byte) (int, error) {
	if c.buf.Len() >= c.max {
		c.truncated = true
		return len(p), nil
	}
	remaining := c.max - c.buf.Len()
	if len(p) > remaining {
		c.truncated = true
		_, _ = c.buf.Write(p[:remaining])
		return len(p), nil
	}
	return c.buf.Write(p)
}

func (c *cappedBuffer) String() string {
	out := c.buf.String()
	if c.truncated {
		out += "\n(output truncated)"
	}
	return out
}
