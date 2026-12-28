package bench

import "testing"

func TestArticleConfidence(t *testing.T) {
	stable := []float64{99.9, 100, 100, 100.1, 100.1, 99.8, 100.2, 100}
	faster := []float64{93.9, 94, 94, 94.1, 94.1, 93.8, 94.2, 94}
	noisyControl := []float64{90, 110, 98, 105, 95, 101, 99, 102}
	noisyVariant := []float64{82, 109, 94, 112, 88, 95, 93, 94}
	similar := []float64{97.9, 98, 98, 98.1, 98.1, 97.8, 98.2, 98}
	slower := []float64{107.9, 108, 108, 108.1, 108.1, 107.8, 108.2, 108}
	tests := []struct {
		name             string
		control, variant []float64
		want             string
	}{
		{"stable 94", stable, faster, "faster"},
		{"noisy 94", noisyControl, noisyVariant, "uncertain"},
		{"stable 98", stable, similar, "similar"},
		{"stable 108", stable, slower, "slower"},
		{"two samples", []float64{99, 101}, []float64{80, 82}, "uncertain"},
	}
	for _, tc := range tests {
		r := bca(tc.control, tc.variant, .95, 100000, 5)
		verdict := r.Inconclusive
		if verdict == "" {
			switch {
			case r.Significant && r.Ratio < 1:
				verdict = "faster"
			case r.Significant:
				verdict = "slower"
			default:
				verdict = "similar"
			}
		}
		t.Logf("%-12s n=%d+%d medians=%.1f/%.1f ratio=%.4f CI=[%.4f, %.4f] blocks=%d/%d verdict=%s",
			tc.name, len(tc.control), len(tc.variant), r.MedianControl, r.MedianVariant,
			r.Ratio, r.RatioCI[0], r.RatioCI[1], blockSize(tc.control), blockSize(tc.variant), verdict)
		if verdict != tc.want {
			t.Fatalf("%s: got %q, want %q", tc.name, verdict, tc.want)
		}
	}
}
