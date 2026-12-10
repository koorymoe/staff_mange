package ear

type Term struct {
	ID       string `json:"id"`
	Term     string `json:"term"`
	Meaning  string `json:"meaning"`
	Category string `json:"category"`
	Source   string `json:"source"`
}

type Fix struct {
	ID     string `json:"id"`
	Wrong  string `json:"wrong"`
	Right  string `json:"right"`
	Source string `json:"source"`
}

type Lexicon struct {
	Terms []Term `json:"terms"`
	Fixes []Fix  `json:"fixes"`
	Total int    `json:"total"` // كل الكلمات الفعّالة (مو بس المعروضة)
}

type LearnIn struct {
	Term    string `json:"term"`
	Meaning string `json:"meaning"`
	HeardAs string `json:"heardAs"`
}

type StopIn struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}
