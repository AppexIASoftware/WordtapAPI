package repositories

import "testing"

func TestCompletionReplacement(t *testing.T) {
	cases := []struct {
		name         string
		prevBest     int
		rewardXP     int
		stars        int
		wantObtained int
		wantDelta    int
		wantNewBest  int
	}{
		{"first win one star of 10", 0, 10, 1, 3, 3, 3},
		{"replay same stars replaces with same", 3, 10, 1, 3, 0, 3},
		{"improve to two stars", 3, 10, 2, 7, 4, 7},
		{"improve to three stars", 7, 10, 3, 10, 3, 10},
		{"worse replay lowers stored value", 10, 10, 1, 3, -7, 3},
		{"zero stars replaces with zero", 10, 10, 0, 0, -10, 0},
		{"unset reward falls back to base 30", 0, 0, 3, 30, 30, 30},
		{"unset reward two stars from previous", 10, -5, 2, 20, 10, 20},
		{"stars clamped above three", 0, 20, 9, 20, 20, 20},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			obtained, delta, newBest := completionReplacement(tc.prevBest, tc.rewardXP, tc.stars)
			if obtained != tc.wantObtained || delta != tc.wantDelta || newBest != tc.wantNewBest {
				t.Fatalf("completionReplacement(%d, %d, %d) = (%d, %d, %d), want (%d, %d, %d)", tc.prevBest, tc.rewardXP, tc.stars, obtained, delta, newBest, tc.wantObtained, tc.wantDelta, tc.wantNewBest)
			}
		})
	}
}
