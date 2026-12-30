package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/motifpath/event-ingestion/internal/domain"
)

func TestValidPracticeItemKey(t *testing.T) {
	const id = "6ea2d087-ab9c-59dc-9657-8546025414d2"
	const other = "1f0c0d1e-5555-4555-8555-555555555555"

	cases := []struct {
		key  string
		want bool
	}{
		{"fretboard_cell:" + id + ":5:3", true},
		{"fretboard_cell:" + id + ":1:0", true},
		{"fretboard_cell:" + id + ":12:21", true},
		{"exercise:" + id, true},
		{"play_along:" + id, true},
		{"chord_change:" + id + ":" + other, true},
		{"diagram_shape:" + id, true},
		{"diatonic_chord:G:vi", true},
		{"diatonic_chord:F#:viio", true},
		{"chord_function:Db:V", true},
		{"chart_progression:I-V-vi-IV", true},
		{"chart_progression:12-bar-blues", true},
		{"chart_progression:major/I-bVII-IV-I", true},
		{"chart_progression:major/I-#VI-IV-I", true},
		{"heard_progression:major/I-bVII-IV-I", true},
		{"progression_keys:" + id + ":major/Imaj7-iih7-viio7-bVImaj7", true},
		{"heard_chord:ii", true},
		{"heard_progression:ii-V-I", true},
		{"heard_chord_quality:dominant7", true},
		{"heard_chord_quality:augmented", true},
		{"heard_chord_quality:minor7", true},
		{"heard_chord_quality:major7", true},
		{"heard_chord_quality:half_diminished7", false},
		{"heard_chord_quality:sus4", false},
		{"chord_voicing:" + id, true},
		{"root_fifth:" + id + ":Am", true},
		{"root_fifth:" + id + ":Bbdim", true},
		{"root_change:" + id + ":C:G7", true},
		{"guide_tone:" + id + ":ii-V-I", true},
		{"guide_tone:" + id + ":major/I-bVII-IV-I", true},
		{"song:" + id + ":" + other, true},

		{"", false},
		{"fretboard:" + id + ":5:3", false},
		{"fretboard_cell:" + id + ":0:3", false},
		{"fretboard_cell:" + id + ":05:3", false},
		{"fretboard_cell:" + id + ":5:03", false},
		{"fretboard_cell:" + id + ":5", false},
		{"exercise:" + "6EA2D087-AB9C-59DC-9657-8546025414D2", false},
		{"exercise:not-a-uuid", false},
		{"play_along:" + id + ":90", false},
		{"chord_change:" + id, false},
		{"diagram_shape:" + id + ":" + other, false},
		{" exercise:" + id, false},
		{"diatonic_chord:Gb:vi", false},
		{"diatonic_chord:G:VI", false},
		{"diatonic_chord:G:vii°", false},
		{"chord_function:G", false},
		{"chart_progression:", false},
		{"chart_progression:-I-V", false},
		{"chart_progression:dorian/I-V", false},
		{"chart_progression:major/", false},
		{"chart_progression:I-#V", false},
		{"heard_chord:G:vi", false},
		{"chord_voicing:" + id + ":" + other, false},
		{"root_fifth:" + id + ":Amaj7", false},
		{"root_change:" + id + ":C", false},
		{"guide_tone:" + id, false},
		{"song:" + id, false},
		{"song:" + id + ":I-IV-V-I", false},
		{"fretboard_note:" + id + ":F#", false},
	}

	for _, tc := range cases {
		t.Run(tc.key, func(t *testing.T) {
			assert.Equal(t, tc.want, domain.ValidPracticeItemKey(tc.key))
		})
	}
}

func TestPracticeResponse_IsTimed(t *testing.T) {
	latency := 1800
	tempo := 90

	assert.True(t, domain.PracticeResponse{Type: domain.PracticeResponseNameTheNote, NoteName: "C", LatencyMs: &latency}.IsTimed())
	assert.True(t, domain.PracticeResponse{Type: domain.PracticeResponseOptionChoice, LatencyMs: &latency}.IsTimed())
	assert.False(t, domain.PracticeResponse{Type: domain.PracticeResponseSelfRating, Rating: domain.SelfRatingClean, TempoBPM: &tempo}.IsTimed())
}
