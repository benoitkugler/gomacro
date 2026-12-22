package main

import "testing"

func TestHasDart(t *testing.T) {
	tests := []struct {
		name    string
		actions Actions
		want    bool
	}{
		{
			name:    "empty",
			actions: nil,
			want:    false,
		},
		{
			name: "only go action",
			actions: Actions{
				{Mode: goUnionsGen, Output: "out.go"},
			},
			want: false,
		},
		{
			name: "dart action",
			actions: Actions{
				{Mode: dartGen, Output: "out.dart"},
			},
			want: true,
		},
		{
			name: "dart api action only",
			actions: Actions{
				{Mode: dartApiGen, Output: "api.dart"},
			},
			want: true,
		},
		{
			name: "dart api alongside go action",
			actions: Actions{
				{Mode: goUnionsGen, Output: "out.go"},
				{Mode: dartApiGen, Output: "api.dart"},
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.actions.hasDart(); got != tt.want {
				t.Fatalf("hasDart() = %v, want %v", got, tt.want)
			}
		})
	}
}
