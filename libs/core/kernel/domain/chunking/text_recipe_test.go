package chunking

import "testing"

func TestTheTextVersionRecipeNamesTheReaderAndTheSizesInForce(t *testing.T) {
	want := "text-version-1/large=200+40/small=50+10/limit=1000"
	if got := GetTextVersionRecipe(Sizes{}); got != want {
		t.Errorf("recipe of the default sizes = %q, want %q", got, want)
	}
	if got := GetTextVersionRecipe(Sizes{}.Resolve()); got != want {
		t.Errorf("recipe of the resolved sizes = %q, want %q", got, want)
	}

	want = "text-version-1/large=100+20/small=21+5/limit=900"
	if got := GetTextVersionRecipe(Sizes{Large: 100, LargeOverlap: 20, Small: 21, SmallOverlap: 5, Limit: 900}); got != want {
		t.Errorf("recipe = %q, want %q", got, want)
	}
}
