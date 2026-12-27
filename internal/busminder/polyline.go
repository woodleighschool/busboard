package busminder

// lastPoint reads the most recent point in a Google encoded polyline.
func lastPoint(encoded string) (float64, float64, bool) {
	var lat, lng int
	for encoded != "" {
		dLat, rest, ok := delta(encoded)
		if !ok {
			return 0, 0, false
		}
		dLng, rest, ok := delta(rest)
		if !ok {
			return 0, 0, false
		}
		lat += dLat
		lng += dLng
		if lat < -9000000 || lat > 9000000 || lng < -18000000 || lng > 18000000 {
			return 0, 0, false
		}
		encoded = rest
	}
	return float64(lat) / 1e5, float64(lng) / 1e5, lat != 0 || lng != 0
}

func delta(encoded string) (int, string, bool) {
	var value uint
	for i := range min(len(encoded), 6) {
		if encoded[i] < 63 || encoded[i] > 126 {
			break
		}
		part := uint(encoded[i] - 63)
		value |= (part & 31) << (5 * i)
		if part < 32 {
			if value&1 != 0 {
				return ^int(value >> 1), encoded[i+1:], true
			}
			return int(value >> 1), encoded[i+1:], true
		}
	}
	return 0, "", false
}
