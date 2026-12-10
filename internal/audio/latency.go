package audio

import "time"

// LatencyReporter is implemented by a backend that can say how much audio it
// has handed to the device but the device has not played yet. It is optional:
// the stub and the test backend do not report anything, and the engine treats
// that as zero rather than as an error.
type LatencyReporter interface {
	OutputLatencyFrames() int
}

// OutputLatency is the device's unplayed queue. It is the measured half of the
// round trip — the number a user types into `latency` has this as a floor.
func (e *Engine) OutputLatency() time.Duration {
	lr, ok := e.backend.(LatencyReporter)
	if !ok {
		return 0
	}
	frames := lr.OutputLatencyFrames()
	if frames <= 0 || e.sr <= 0 {
		return 0
	}
	return time.Duration(float64(frames) / float64(e.sr) * float64(time.Second))
}
