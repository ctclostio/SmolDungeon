package main

import (
	"reflect"
	"testing"
)

func TestExtractRaceSuggestions(t *testing.T) {
	always := []string{"See all races", "Ask for recommendation"}
	tests := []struct {
		name    string
		message string
		want    []string
	}{
		{"elf inside another word", "Tell me about yourself! A Human would suit you.", []string{"Choose Human"}},
		{"singular", "An Elf, perhaps?", []string{"Choose Elf"}},
		{"plural", "Elves are graceful and dwarves are sturdy.", []string{"Choose Elf", "Choose Dwarf"}},
	}

	dm := &DMAssistant{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := dm.extractSuggestions(tt.message, "race selection")
			want := append(append([]string{}, tt.want...), always...)
			if !reflect.DeepEqual(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}
