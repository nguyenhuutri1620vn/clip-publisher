package service

import "testing"

func TestLastMeaningful(t *testing.T) {
	cases := []struct {
		name, out, want string
	}{
		{
			name: "voice too long explains the slide and the fix",
			out: "$ make-voice-free voice ket.txt ket.wav\n" +
				"ERROR ket: voice is 15.22 s, outside 0.3-14.0 s; split this slide's narration in history-shorts\n" +
				"ERROR voice command failed for ket (exit 3)\n",
			want: `Lời đọc cảnh "ket" dài 15.22 s, vượt giới hạn 0.3–14.0 s. Rút gọn lời đọc cảnh này (hoặc tách thành 2 cảnh) rồi render lại.`,
		},
		{
			name: "generic voice failure falls back to the reason line before it",
			out: "ERROR ket: model crashed\n" +
				"ERROR voice command failed for ket (exit 1)\n",
			want: "ERROR ket: model crashed",
		},
		{
			name: "voice failure with no reason keeps the generic line",
			out:  "Traceback...\nERROR voice command failed for ket (exit 1)\n",
			want: "ERROR voice command failed for ket (exit 1)",
		},
		{
			name: "other errors unchanged",
			out:  "ERROR first\nsome output\nERROR render failed\n",
			want: "ERROR render failed",
		},
		{
			name: "no error uses the last line",
			out:  "a\nb\n",
			want: "b",
		},
		{
			name: "empty",
			out:  "",
			want: "không có output",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := lastMeaningful(c.out); got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}
