package entities

// GameType define los 12 tipos de minijuegos disponibles en WordTap.
type GameType string

const (
	GameTypeMatch            GameType = "match"
	GameTypeMemory           GameType = "memory"
	GameTypeWordSearch       GameType = "word_search"
	GameTypeHangman          GameType = "hangman"
	GameTypeSpeedTranslation GameType = "speed_translation"
	GameTypeMultipleChoice   GameType = "multiple_choice"
	GameTypeWordScramble     GameType = "word_scramble"
	GameTypeSentenceBuilder  GameType = "sentence_builder"
	GameTypeFillIn           GameType = "fill_in"
	GameTypeCrossword        GameType = "crossword"
	GameTypeListening        GameType = "listening"
	GameTypePhrasalVerbs     GameType = "phrasal_verbs"
)
