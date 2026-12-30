//go:build integration

package repo

import (
	"context"
	"slices"
	"strings"
	"testing"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/motifpath/core-domain/internal/adapters/repo/ent"
	"github.com/motifpath/core-domain/internal/domain"
)

// playAlongDiagram is a diagram of kind on instrumentIDs (the first being
// its layout) classified under skills and concepts, with a one-note
// playback when playable.
func playAlongDiagram(kind domain.DiagramKind, playable bool, skills, concepts []domain.KnowledgeNode, instrumentIDs ...string) domain.Diagram {
	position := uuid.NewString()
	d := domain.Diagram{
		ID: uuid.NewString(), InstrumentID: instrumentIDs[0], InstrumentIDs: instrumentIDs, Kind: kind, CreatedBy: uuid.NewString(),
		Names: domain.LocalizedText{"en": "Lick"}, LabelDisplay: domain.LabelDisplayInterval,
		Positions: []domain.Position{{ID: position, Interval: "R", NoteName: "A", Shape: domain.PositionShapeDot, String: intPtr(6), Fret: intPtr(5)}},
		Skills:    skills, Concepts: concepts, CreatedAt: fixedAt,
	}
	if playable {
		playbackID := uuid.NewString()
		d.Playbacks = []domain.DiagramPlayback{{
			ID: playbackID, Names: domain.LocalizedText{"en": "Lick"}, TempoBPM: 80, TimeSignature: domain.DefaultTimeSignature,
			Steps: []domain.SequenceStep{{PositionIDs: []string{position}, Value: domain.NoteValue{Num: 1, Den: 4}, Strum: domain.StrumNone}},
		}}
		d.DefaultPlaybackID = &playbackID
	}
	return d
}

func TestEntNodeItemSource_ClassifiedItems(t *testing.T) {
	client := setupPostgres(t)
	ctx := context.Background()
	instruments := NewEntInstrumentRepository(client)
	diagrams := NewEntDiagramRepository(client)
	exercises := NewEntExerciseRepository(client)
	source := NewEntNodeItemSource(client)

	guitar, electric, bass := frettedInstrument(), frettedInstrument(), frettedInstrument()
	for _, i := range []domain.Instrument{guitar, electric, bass} {
		require.NoError(t, instruments.Create(ctx, i))
	}
	skill := seedSkill(t, ctx, client, "low-strings-"+uuid.NewString())
	concept := seedConcept(t, ctx, client, "intervals-"+uuid.NewString())
	none := []domain.KnowledgeNode{}

	shared := playAlongDiagram(domain.DiagramKindBasic, true, []domain.KnowledgeNode{skill}, []domain.KnowledgeNode{concept}, guitar.ID, electric.ID)
	silent := playAlongDiagram(domain.DiagramKindBasic, false, []domain.KnowledgeNode{skill}, none, guitar.ID)
	custom := playAlongDiagram(domain.DiagramKindCustom, true, []domain.KnowledgeNode{skill}, none, guitar.ID)
	bassLine := playAlongDiagram(domain.DiagramKindBasic, true, []domain.KnowledgeNode{skill}, none, bass.ID)
	// A chord catalog voicing plays like a play-along but is not practised
	// on its own yet, so it never counts toward a node's level.
	voicing := playAlongDiagram(domain.DiagramKindBasic, true, []domain.KnowledgeNode{skill}, []domain.KnowledgeNode{concept}, guitar.ID, electric.ID)
	voicing.Purpose = domain.DiagramPurposeChordVoicing
	for _, d := range []domain.Diagram{shared, silent, custom, bassLine, voicing} {
		require.NoError(t, diagrams.Create(ctx, d))
	}
	anyDrill := instrumentExercise("Any-instrument drill", skill)
	anyDrill.Concepts = []domain.KnowledgeNode{concept}
	guitarDrill := instrumentExercise("Guitar drill", skill, guitar.ID)
	bassDrill := instrumentExercise("Bass drill", skill, bass.ID)
	for _, e := range []domain.Exercise{anyDrill, guitarDrill, bassDrill} {
		require.NoError(t, exercises.Create(ctx, e, testOwnership(t, domain.ContentExercise, e.ID)))
	}
	// mine keeps the items this test created: the migrations install
	// catalog items too.
	created := []string{
		domain.PlayAlongItemKey(shared.ID), domain.PlayAlongItemKey(silent.ID), domain.PlayAlongItemKey(custom.ID), domain.PlayAlongItemKey(bassLine.ID),
		domain.PlayAlongItemKey(voicing.ID),
		domain.ExerciseItemKey(anyDrill.ID), domain.ExerciseItemKey(guitarDrill.ID), domain.ExerciseItemKey(bassDrill.ID),
	}
	mine := func(items []domain.ClassifiedItem) []domain.ClassifiedItem {
		kept := []domain.ClassifiedItem{}
		for _, item := range items {
			if slices.Contains(created, item.ItemKey) {
				slices.Sort(item.NodeIDs)
				kept = append(kept, item)
			}
		}
		return kept
	}
	both := []string{skill.ID, concept.ID}
	slices.Sort(both)

	tests := []struct {
		name       string
		instrument string
		want       []domain.ClassifiedItem
	}{
		{
			name:       "playable basic diagrams for the instrument and exercises for it or for every instrument, with their nodes",
			instrument: guitar.ID,
			want: []domain.ClassifiedItem{
				{ItemKey: domain.PlayAlongItemKey(shared.ID), NodeIDs: both},
				{ItemKey: domain.ExerciseItemKey(anyDrill.ID), NodeIDs: both},
				{ItemKey: domain.ExerciseItemKey(guitarDrill.ID), NodeIDs: []string{skill.ID}},
			},
		},
		{
			name:       "a diagram counts for every instrument it is linked to",
			instrument: electric.ID,
			want: []domain.ClassifiedItem{
				{ItemKey: domain.PlayAlongItemKey(shared.ID), NodeIDs: both},
				{ItemKey: domain.ExerciseItemKey(anyDrill.ID), NodeIDs: both},
			},
		},
		{
			name:       "another layout keeps its own items",
			instrument: bass.ID,
			want: []domain.ClassifiedItem{
				{ItemKey: domain.PlayAlongItemKey(bassLine.ID), NodeIDs: []string{skill.ID}},
				{ItemKey: domain.ExerciseItemKey(anyDrill.ID), NodeIDs: both},
				{ItemKey: domain.ExerciseItemKey(bassDrill.ID), NodeIDs: []string{skill.ID}},
			},
		},
		{
			name:       "no instrument has only the items for every instrument",
			instrument: "",
			want: []domain.ClassifiedItem{
				{ItemKey: domain.ExerciseItemKey(anyDrill.ID), NodeIDs: both},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := source.ClassifiedItems(ctx, tt.instrument)

			require.NoError(t, err)
			assert.ElementsMatch(t, tt.want, mine(got))
		})
	}

	t.Run("a malformed instrument id has no items", func(t *testing.T) {
		got, err := source.ClassifiedItems(ctx, "not-a-uuid")

		require.NoError(t, err)
		assert.Empty(t, got)
	})
}

// TestEntNodeItemSource_FretboardCells reads the cells of the catalog the
// migrations install, so it migrates an empty database rather than creating
// the bare schema.
func TestEntNodeItemSource_FretboardCells(t *testing.T) {
	ctx := context.Background()
	db := startMigrationPostgres(t, ctx)
	for _, file := range migrationFiles(t) {
		_, err := execMigrationFile(ctx, db, file)
		require.NoError(t, err)
	}
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	source := NewEntNodeItemSource(client)
	rootStrings := catalogID("knowledge-node/find-notes-root-strings")
	topStrings := catalogID("knowledge-node/find-notes-top-strings")

	// cells keeps the fretboard cells of items, by the skill they serve.
	cells := func(items []domain.ClassifiedItem) map[string][]string {
		bySkill := map[string][]string{}
		for _, item := range items {
			if strings.HasPrefix(item.ItemKey, string(domain.PracticeItemKindFretboardCell)+":") {
				require.Len(t, item.NodeIDs, 1, item.ItemKey)
				bySkill[item.NodeIDs[0]] = append(bySkill[item.NodeIDs[0]], item.ItemKey)
			}
		}
		return bySkill
	}

	t.Run("the guitar has the catalog's 72 cells, on its own layout, under their skills", func(t *testing.T) {
		got, err := source.ClassifiedItems(ctx, acousticGuitarID)

		require.NoError(t, err)
		bySkill := cells(got)
		assert.Len(t, bySkill[rootStrings], 24)
		assert.Len(t, bySkill[topStrings], 48)
		assert.Contains(t, bySkill[rootStrings], domain.FretboardCellItemKey(acousticGuitarID, 6, 0))
		assert.Contains(t, bySkill[topStrings], domain.FretboardCellItemKey(acousticGuitarID, 1, 11))
	})

	t.Run("an electric guitar shares the guitar layout's cells, with the same item keys", func(t *testing.T) {
		guitar, err := source.ClassifiedItems(ctx, acousticGuitarID)
		require.NoError(t, err)
		electric, err := source.ClassifiedItems(ctx, electricGuitarID)
		require.NoError(t, err)

		assert.Equal(t, cells(guitar), cells(electric))
	})

	t.Run("the bass has its own layout's 48 cells", func(t *testing.T) {
		got, err := source.ClassifiedItems(ctx, electricBassID)

		require.NoError(t, err)
		bySkill := cells(got)
		assert.Len(t, bySkill[rootStrings], 24)
		assert.Len(t, bySkill[topStrings], 24)
		assert.Contains(t, bySkill[rootStrings], domain.FretboardCellItemKey(electricBassID, 4, 0))
	})

	t.Run("an instrument of another geometry has no cells", func(t *testing.T) {
		seven := frettedInstrument()
		seven.StringCount = intPtr(7)
		seven.Tuning = []string{"B1", "E2", "A2", "D3", "G3", "B3", "E4"}
		require.NoError(t, NewEntInstrumentRepository(client).Create(ctx, seven))

		got, err := source.ClassifiedItems(ctx, seven.ID)

		require.NoError(t, err)
		assert.Empty(t, cells(got))
	})

	t.Run("no instrument has no cells", func(t *testing.T) {
		got, err := source.ClassifiedItems(ctx, "")

		require.NoError(t, err)
		assert.Empty(t, cells(got))
	})

	t.Run("a range on a string its layout doesn't have is skipped, and the layout's other cells stay", func(t *testing.T) {
		findOctaves := catalogID("knowledge-node/find-octaves")
		_, err := db.ExecContext(ctx, `INSERT INTO fretboard_cell_ranges (id, skill_id, layout_instrument_id, strings, from_fret, to_fret)
			VALUES ($1, $2, $3, '[5]', 0, 11)`, uuid.NewString(), findOctaves, electricBassID)
		require.NoError(t, err)

		got, err := source.ClassifiedItems(ctx, electricBassID)

		require.NoError(t, err)
		bySkill := cells(got)
		assert.Empty(t, bySkill[findOctaves])
		assert.Len(t, bySkill[rootStrings], 24)
		assert.Len(t, bySkill[topStrings], 24)
	})
}

func TestEntNodeItemSource_HarmonyItems(t *testing.T) {
	ctx := context.Background()
	db := startMigrationPostgres(t, ctx)
	for _, file := range migrationFiles(t) {
		_, err := execMigrationFile(ctx, db, file)
		require.NoError(t, err)
	}
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	source := NewEntNodeItemSource(client)

	harmony := func(items []domain.ClassifiedItem) map[string][]string {
		byKey := map[string][]string{}
		for _, item := range items {
			kind, _, _ := strings.Cut(item.ItemKey, ":")
			switch domain.PracticeItemKind(kind) {
			case domain.PracticeItemKindDiatonicChord, domain.PracticeItemKindChordFunction, domain.PracticeItemKindChartProgression:
				byKey[item.ItemKey] = item.NodeIDs
			}
		}
		return byKey
	}

	t.Run("every instrument has the numeral items of every key but the tonic, under their family's nodes", func(t *testing.T) {
		for _, instrumentID := range []string{acousticGuitarID, electricBassID, ""} {
			got, err := source.ClassifiedItems(ctx, instrumentID)
			require.NoError(t, err)
			items := harmony(got)

			assert.ElementsMatch(t, []string{catalogID("knowledge-node/diatonic-chords"), catalogID("knowledge-node/roman-numerals")}, items["diatonic_chord:G:vi"], instrumentID)
			assert.Equal(t, []string{catalogID("knowledge-node/chord-function")}, items["chord_function:D:V"], instrumentID)
			assert.NotContains(t, items, "diatonic_chord:G:I", "the tonic is never an item")
			count := 0
			for key := range items {
				if !strings.HasPrefix(key, string(domain.PracticeItemKindChartProgression)) {
					count++
				}
			}
			assert.Equal(t, 2*72, count, instrumentID)
		}
	})

	t.Run("every progression is a chart item under read-chord-charts and its own nodes", func(t *testing.T) {
		got, err := source.ClassifiedItems(ctx, acousticGuitarID)
		require.NoError(t, err)
		items := harmony(got)

		assert.ElementsMatch(t, []string{
			catalogID("knowledge-node/read-chord-charts"), catalogID("knowledge-node/common-progressions"), catalogID("knowledge-node/cadences"),
		}, items["chart_progression:ii-V-I"])
		charts := 0
		for key := range items {
			if strings.HasPrefix(key, string(domain.PracticeItemKindChartProgression)) {
				charts++
			}
		}
		assert.Equal(t, 10, charts)
	})
}

func TestEntNodeItemSource_ChartOnlyProgressions(t *testing.T) {
	ctx := context.Background()
	db := startMigrationPostgres(t, ctx)
	for _, file := range migrationFiles(t) {
		_, err := execMigrationFile(ctx, db, file)
		require.NoError(t, err)
	}
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	source := NewEntNodeItemSource(client)
	client.Progression.Create().SetID(uuid.New()).SetKey("major/I-bVII-IV-I").SetMode("major").SetBars([]string{"I", "♭VII", "IV", "I"}).
		SetNodeIds([]string{catalogID("knowledge-node/common-progressions")}).SetConfusable([]string{}).
		SetNames(map[string]string{"en": "I–♭VII–IV–I"}).SaveX(ctx)

	got, err := source.ClassifiedItems(ctx, acousticGuitarID)
	require.NoError(t, err)

	keys := make([]string, len(got))
	for i, item := range got {
		keys[i] = item.ItemKey
	}
	assert.Contains(t, keys, "chart_progression:ii-V-I")
	for _, key := range keys {
		assert.NotContains(t, key, "major/I-bVII-IV-I", "a chart-only progression is never a practice subject")
	}
}

func TestEntNodeItemSource_FretboardLayouts(t *testing.T) {
	ctx := context.Background()
	db := startMigrationPostgres(t, ctx)
	for _, file := range migrationFiles(t) {
		_, err := execMigrationFile(ctx, db, file)
		require.NoError(t, err)
	}
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	source := NewEntNodeItemSource(client)

	layoutIDs := func(t *testing.T, instrumentID string) []string {
		t.Helper()
		layouts, err := source.FretboardLayouts(ctx, instrumentID)
		require.NoError(t, err)
		ids := make([]string, len(layouts))
		for i, l := range layouts {
			ids[i] = l.ID
		}
		return ids
	}

	t.Run("an acoustic and an electric guitar play on the guitar layout", func(t *testing.T) {
		assert.Equal(t, []string{acousticGuitarID}, layoutIDs(t, acousticGuitarID))
		assert.Equal(t, []string{acousticGuitarID}, layoutIDs(t, electricGuitarID))
	})

	t.Run("a bass plays on its own layout", func(t *testing.T) {
		assert.Equal(t, []string{electricBassID}, layoutIDs(t, electricBassID))
	})

	t.Run("an instrument of no layout's geometry, or none at all, has none", func(t *testing.T) {
		seven := frettedInstrument()
		seven.StringCount = intPtr(7)
		seven.Tuning = []string{"B1", "E2", "A2", "D3", "G3", "B3", "E4"}
		require.NoError(t, NewEntInstrumentRepository(client).Create(ctx, seven))

		assert.Empty(t, layoutIDs(t, seven.ID))
		assert.Empty(t, layoutIDs(t, uuid.NewString()))
		assert.Empty(t, layoutIDs(t, "not-a-uuid"))
	})
}

func TestEntNodeItemSource_HearItems(t *testing.T) {
	ctx := context.Background()
	db := startMigrationPostgres(t, ctx)
	for _, file := range migrationFiles(t) {
		_, err := execMigrationFile(ctx, db, file)
		require.NoError(t, err)
	}
	client := ent.NewClient(ent.Driver(entsql.OpenDB(dialect.Postgres, db)))
	source := NewEntNodeItemSource(client)

	heard := func(items []domain.ClassifiedItem, kind domain.PracticeItemKind) map[string][]string {
		byKey := map[string][]string{}
		for _, item := range items {
			if strings.HasPrefix(item.ItemKey, string(kind)+":") {
				byKey[item.ItemKey] = item.NodeIDs
			}
		}
		return byKey
	}

	t.Run("every instrument has a heard chord for each numeral but the tonic, under the ear nodes", func(t *testing.T) {
		for _, instrumentID := range []string{acousticGuitarID, electricBassID, ""} {
			got, err := source.ClassifiedItems(ctx, instrumentID)
			require.NoError(t, err)
			items := heard(got, domain.PracticeItemKindHeardChord)

			assert.Len(t, items, 6, instrumentID)
			assert.ElementsMatch(t, []string{catalogID("knowledge-node/hear-chord-quality"), catalogID("knowledge-node/hear-progressions")}, items["heard_chord:vi"], instrumentID)
			assert.NotContains(t, items, "heard_chord:I", "the tonic is never an item")
		}
	})

	t.Run("every instrument has a heard chord quality for each quality, under hear-chord-quality only", func(t *testing.T) {
		for _, instrumentID := range []string{acousticGuitarID, electricBassID, ""} {
			got, err := source.ClassifiedItems(ctx, instrumentID)
			require.NoError(t, err)
			items := heard(got, domain.PracticeItemKindHeardChordQuality)

			assert.Len(t, items, 7, instrumentID)
			assert.Equal(t, []string{catalogID("knowledge-node/hear-chord-quality")}, items["heard_chord_quality:diminished"], instrumentID)
			assert.Equal(t, []string{catalogID("knowledge-node/hear-chord-quality")}, items["heard_chord_quality:minor7"], instrumentID)
		}
	})

	t.Run("every 4-bar progression is a heard item under hear-progressions and its own nodes, and no 12-bar one", func(t *testing.T) {
		got, err := source.ClassifiedItems(ctx, electricBassID)
		require.NoError(t, err)
		items := heard(got, domain.PracticeItemKindHeardProgression)

		assert.Len(t, items, 8)
		assert.ElementsMatch(t, []string{
			catalogID("knowledge-node/hear-progressions"), catalogID("knowledge-node/common-progressions"), catalogID("knowledge-node/cadences"),
		}, items["heard_progression:ii-V-I"])
		assert.NotContains(t, items, "heard_progression:12-bar-blues")
		assert.NotContains(t, items, "heard_progression:12-bar-blues-quick-change")
	})
}
