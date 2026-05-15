package main

import "testing"

func TestExtractPodNameFromHost(t *testing.T) {
	tests := []struct {
		name    string
		host    string
		suffix  string
		want    string
		wantErr bool
	}{
		{name: "with suffix", host: "pod-a.example.com", suffix: ".example.com", want: "pod-a"},
		{name: "with port", host: "pod-a.example.com:8443", suffix: ".example.com", want: "pod-a"},
		{name: "without suffix config", host: "pod-a.example.com", want: "pod-a"},
		{name: "suffix mismatch", host: "pod-a.other.com", suffix: ".example.com", wantErr: true},
		{name: "invalid pod name", host: "-bad.example.com", suffix: ".example.com", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ExtractPodNameFromHost(tt.host, tt.suffix)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
