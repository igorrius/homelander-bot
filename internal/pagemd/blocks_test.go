package pagemd_test

import (
	"reflect"
	"testing"

	"github.com/igorrius/homelander-bot/internal/pagemd"
)

func TestBlocks(t *testing.T) {
	got := pagemd.Blocks("Затвердити **15,00 грн** за м².\nДо 20 числа\n\n- перший\n- другий\n  1. вкладений\n\n## Разом\n\n<b>x</b> [кошторис](https://example.com)")
	want := []pagemd.Block{
		{Lines: [][]pagemd.Run{{{Text: "Затвердити "}, {Text: "15,00 грн", Bold: true}, {Text: " за м²."}}, {{Text: "До 20 числа"}}}},
		{Level: 1, Marker: "–", Lines: [][]pagemd.Run{{{Text: "перший"}}}},
		{Level: 1, Marker: "–", Lines: [][]pagemd.Run{{{Text: "другий"}}}},
		{Level: 2, Marker: "1.", Lines: [][]pagemd.Run{{{Text: "вкладений"}}}},
		{Lines: [][]pagemd.Run{{{Text: "Разом", Bold: true}}}},
		{Lines: [][]pagemd.Run{{{Text: "x кошторис"}}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Blocks:\n got %+v\nwant %+v", got, want)
	}
	if b := pagemd.Blocks(" \n"); len(b) != 0 {
		t.Errorf("an empty text has blocks: %+v", b)
	}
}
