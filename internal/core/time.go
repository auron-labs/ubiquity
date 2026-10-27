package core

// FloatTime mirrors stat's seconds-plus-fraction conversion in the reference.
func FloatTime(ns int64) float64 {
	seconds, fraction := ns/1e9, ns%1e9
	if fraction < 0 {
		seconds--
		fraction += 1e9
	}
	return float64(seconds) + float64(fraction)/1e9
}
