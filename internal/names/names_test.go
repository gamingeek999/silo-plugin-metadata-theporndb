package names

import "testing"

func TestParse(t *testing.T) {
	for in, want := range map[string]Name{
		"Sample Model #60123456789ab - A Long Day Out":                                {Source: "Sample Model", ID: "60123456789ab", Title: "A Long Day Out"},
		"Pornhub- Sample #ph5a123456789ab - A Title [1440p]":                          {Source: "Sample", ID: "ph5a123456789ab", Title: "A Title"},
		"FansDB- Sample (onlyfans) #01234567-89ab - A Title":                          {Source: "Sample", ID: "01234567-89ab", Title: "A Title"},
		"Sample Studio #ABC123 s01 - Part One":                                        {Source: "Sample Studio", ID: "ABC123", Title: "Part One"},
		"Sample Model - Some Title – Extra samplemodel":                               {Source: "Sample Model", Title: "Some Title – Extra", Full: "Sample Model - Some Title – Extra samplemodel"},
		"Sample Goes Outside PimpBunny":                                               {Title: "Sample Goes Outside", PimpBunny: true},
		"Honey - Goes Outside PimpBunny [1440p]":                                      {Source: "Honey", Title: "Goes Outside", Full: "Honey - Goes Outside", PimpBunny: true},
		"Sample Walks Slowly Around The Garden With A View Of The Hills And Lake Pim": {Title: "Sample Walks Slowly Around The Garden With A View Of The Hills And Lake", PimpBunny: true},
		"studio 26 05 26 jane sample the visit":                                       {Source: "studio", Date: "2026-05-26", Title: "jane sample the visit"},
		"Just A Title":                                                                {Title: "Just A Title"},
	} {
		if got := Parse(in); got != want {
			t.Errorf("Parse(%q)\n got %+v\nwant %+v", in, got, want)
		}
	}
}

func TestSameTitle(t *testing.T) {
	n := Parse("Sample - It Didn't Rain On Our Picnic")
	for listed, want := range map[string]bool{
		"It didn’t rain on our picnic - Sample": true,
		"It didnt rain on our picnic!":          true,
		"It didn't rain on that day":            false,
	} {
		if n.SameTitle(listed) != want {
			t.Errorf("SameTitle(%q) is not %t", listed, want)
		}
	}
	if Parse("Studio - Try Me").SameTitle("Try me") {
		t.Error("a short title proves nothing")
	}
}

func TestUploaderAtTheEnd(t *testing.T) {
	for _, c := range []struct {
		name, listed string
		want         bool
	}{
		{"A Long Walk Outside Some Uploader", "A long walk outside", true},
		{"Jane - A Long Walk Outside Some Uploader", "A long walk outside", true},
		{"A Long Walk Outside - Jane Sample uploader", "A long walk outside - Jane Sample", true},
		{"A Long Walk Outside Part 2", "A long walk outside", false},
		{"A Long Walk Outside 2", "A long walk outside", false},
		{"A Long Walk Outside With My Good Friend", "A long walk outside", false},
		{"A Walk Outside uploader", "A walk outside", false},
	} {
		if got := Parse(c.name).SameTitle(c.listed); got != c.want {
			t.Errorf("%q as %q: %t", c.name, c.listed, got)
		}
	}
}
