package db

import (
	"database/sql"
	"encoding/json"
	"fmt"

	_ "modernc.org/sqlite"
)

type DB struct {
	Conn *sql.DB
}

type ItemContent struct {
	Question     string   `json:"question"`
	Choices      []string `json:"choices"`
	CorrectIndex int      `json:"correct_index"`
}

type Item struct {
	ID          int64       `json:"id"`
	Domain      string      `json:"domain"`
	Content     ItemContent `json:"content"`
	JLPTLevel   string      `json:"jlpt_level"`
	DifficultyB float64     `json:"difficulty_b"`
}

// Open opens the SQLite database and executes schema initialization.
func Open(dbPath string) (*DB, error) {
	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open database: %w", err)
	}

	// Enable WAL mode and foreign key constraints
	if _, err := conn.Exec("PRAGMA journal_mode = WAL;"); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to enable WAL: %w", err)
	}
	if _, err := conn.Exec("PRAGMA foreign_keys = ON;"); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to enable foreign keys: %w", err)
	}

	db := &DB{Conn: conn}
	if err := db.initSchema(); err != nil {
		conn.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return db, nil
}

func (db *DB) Close() error {
	return db.Conn.Close()
}

func (db *DB) initSchema() error {
	schema := []string{
		`CREATE TABLE IF NOT EXISTS items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			domain TEXT NOT NULL,
			content TEXT NOT NULL,         -- JSON string
			jlpt_level TEXT NOT NULL,
			difficulty_b REAL NOT NULL
		);`,

		`CREATE TABLE IF NOT EXISTS placement_sessions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			started_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			completed_at DATETIME
		);`,

		`CREATE TABLE IF NOT EXISTS placement_responses (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			session_id INTEGER REFERENCES placement_sessions(id) ON DELETE CASCADE,
			domain TEXT NOT NULL,
			item_id INTEGER REFERENCES items(id),
			correct BOOLEAN NOT NULL,
			theta_estimate_after REAL NOT NULL,
			ts DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,

		`CREATE TABLE IF NOT EXISTS domain_ability (
			session_id INTEGER REFERENCES placement_sessions(id) ON DELETE CASCADE,
			domain TEXT NOT NULL,
			theta REAL NOT NULL,
			credible_interval_low REAL NOT NULL,
			credible_interval_high REAL NOT NULL,
			items_administered INTEGER NOT NULL,
			last_updated DATETIME DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (session_id, domain)
		);`,

		`CREATE TABLE IF NOT EXISTS review_state (
			user_item_id INTEGER PRIMARY KEY AUTOINCREMENT,
			item_id INTEGER REFERENCES items(id) ON DELETE CASCADE,
			domain TEXT NOT NULL,
			ease_factor REAL DEFAULT 2.5,
			interval_days INTEGER DEFAULT 0,
			repetitions INTEGER DEFAULT 0,
			due_date DATE NOT NULL,
			last_reviewed DATE,
			first_seen DATE DEFAULT CURRENT_DATE,
			mastered BOOLEAN DEFAULT FALSE
		);`,

		`CREATE TABLE IF NOT EXISTS daily_sessions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			session_date DATE NOT NULL UNIQUE,
			minutes_spent REAL,
			domains_touched TEXT,        -- JSON array
			items_reviewed INTEGER,
			budget_minutes INTEGER,
			completed_at DATETIME
		);`,

		`CREATE TABLE IF NOT EXISTS user_settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,

		`CREATE TABLE IF NOT EXISTS theta_history (
			domain TEXT NOT NULL,
			theta REAL NOT NULL,
			recorded_at DATE NOT NULL,
			source TEXT NOT NULL
		);`,

		`CREATE TABLE IF NOT EXISTS audio_pool (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			audio_filename TEXT NOT NULL UNIQUE,
			transcript TEXT NOT NULL,
			english_translation TEXT NOT NULL,
			jlpt_level TEXT NOT NULL,
			difficulty_b REAL NOT NULL
		);`,

		`CREATE TABLE IF NOT EXISTS downloaded_packs (
			level_name TEXT PRIMARY KEY,
			downloaded_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);`,
	}

	for _, query := range schema {
		if _, err := db.Conn.Exec(query); err != nil {
			return fmt.Errorf("failed executing migration: %w", err)
		}
	}
	return nil
}

// SeedItems seeds questions into the database. It handles JSON serialization.
func (db *DB) SeedItems(items []Item) error {
	tx, err := db.Conn.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare(`
		INSERT INTO items (domain, content, jlpt_level, difficulty_b) 
		VALUES (?, ?, ?, ?)
	`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, item := range items {
		contentJSON, err := json.Marshal(item.Content)
		if err != nil {
			return fmt.Errorf("failed to marshal content: %w", err)
		}
		_, err = stmt.Exec(item.Domain, string(contentJSON), item.JLPTLevel, item.DifficultyB)
		if err != nil {
			return fmt.Errorf("failed to insert item: %w", err)
		}
	}

	return tx.Commit()
}

// GetUnusedItemsForSession returns all items of a domain that have not yet been answered in a placement session.
func (db *DB) GetUnusedItemsForSession(sessionID int64, domain string) ([]Item, error) {
	rows, err := db.Conn.Query(`
		SELECT id, domain, content, jlpt_level, difficulty_b 
		FROM items 
		WHERE domain = ? 
		  AND id NOT IN (
		      SELECT item_id FROM placement_responses WHERE session_id = ? AND domain = ?
		  )
	`, domain, sessionID, domain)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var items []Item
	for rows.Next() {
		var item Item
		var contentStr string
		err := rows.Scan(&item.ID, &item.Domain, &contentStr, &item.JLPTLevel, &item.DifficultyB)
		if err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(contentStr), &item.Content); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, nil
}

// SeedMockDataIfEmpty checks if the database is empty of items, and if so seeds it.
func (db *DB) SeedMockDataIfEmpty() error {
	var count int
	err := db.Conn.QueryRow("SELECT count(*) FROM items").Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}

	var items []Item

	// 1. Vocabulary Items (20 items, distributed N5 to N2)
	vocabItems := []struct {
		Question     string
		Choices      []string
		CorrectIndex int
		Level        string
		Difficulty   float64
	}{
		{"What is the meaning of the word 「食べる」 (taberu)?", []string{"To eat", "To drink", "To read", "To sleep"}, 0, "N5", -2.1},
		{"What is the meaning of the word 「水」 (mizu)?", []string{"Fire", "Water", "Wood", "Gold"}, 1, "N5", -1.9},
		{"What is the meaning of the word 「本」 (hon)?", []string{"Car", "Pen", "Book", "Map"}, 2, "N5", -1.8},
		{"What is the meaning of the word 「先生」 (sensei)?", []string{"Student", "Teacher", "Doctor", "Driver"}, 1, "N5", -2.0},
		{"What is the meaning of the word 「美味しい」 (oishii)?", []string{"Beautiful", "Expensive", "Delicious", "Spicy"}, 2, "N5", -1.7},
		{"What is the meaning of the word 「車」 (kuruma)?", []string{"Bicycle", "Train", "Airplane", "Car"}, 3, "N4", -1.1},
		{"What is the meaning of the word 「新しい」 (atarashii)?", []string{"New", "Old", "Interesting", "Difficult"}, 0, "N4", -0.9},
		{"What is the meaning of the word 「安い」 (yasui)?", []string{"Expensive", "Cheap", "Quiet", "Safe"}, 1, "N4", -1.0},
		{"What is the meaning of the word 「図書館」 (toshokan)?", []string{"Post office", "School", "Library", "Hospital"}, 2, "N4", -1.2},
		{"What is the meaning of the word 「準備」 (junbi)?", []string{"Cleaning", "Cooking", "Departure", "Preparation"}, 3, "N3", -0.1},
		{"What is the meaning of the word 「複雑」 (fukuzatsu)?", []string{"Complex", "Simple", "Beautiful", "Clean"}, 0, "N3", 0.1},
		{"What is the meaning of the word 「興味」 (kyoumi)?", []string{"Dislike", "Interest", "Hobby", "Future"}, 1, "N3", 0.0},
		{"What is the meaning of the word 「相談」 (soudan)?", []string{"Agreement", "Decision", "Consultation", "Apology"}, 2, "N3", -0.2},
		{"What is the meaning of the word 「発表」 (happyou)?", []string{"Discovery", "Explanation", "Promise", "Announcement / Presentation"}, 3, "N3", 0.2},
		{"What is the meaning of the word 「影響」 (eikyou)?", []string{"Influence", "Decision", "Relationship", "Atmosphere"}, 0, "N2", 1.1},
		{"What is the meaning of the word 「貴重」 (kichou)?", []string{"Common", "Valuable / Precious", "Dangerous", "Lively"}, 1, "N2", 0.9},
		{"What is the meaning of the word 「慎重」 (shinchou)?", []string{"Careless", "Polite", "Cautious", "Serious"}, 2, "N2", 1.0},
		{"What is the meaning of the word 「抽象的」 (chuushouteki)?", []string{"Concrete", "Detailed", "General", "Abstract"}, 3, "N2", 1.2},
		{"What is the meaning of the word 「改善」 (kaizen)?", []string{"Improvement", "Deterioration", "Maintenance", "Abolition"}, 0, "N2", 0.8},
		{"What is the meaning of the word 「把握」 (haoku)?", []string{"Rejection", "Grasp / Understanding", "Expansion", "Creation"}, 1, "N2", 1.3},
	}

	for _, v := range vocabItems {
		items = append(items, Item{
			Domain:      "vocab",
			JLPTLevel:   v.Level,
			DifficultyB: v.Difficulty,
			Content: ItemContent{
				Question:     v.Question,
				Choices:      v.Choices,
				CorrectIndex: v.CorrectIndex,
			},
		})
	}

	// 2. Kanji Items (20 items, distributed N5 to N2)
	kanjiItems := []struct {
		Question     string
		Choices      []string
		CorrectIndex int
		Level        string
		Difficulty   float64
	}{
		{"Select the correct kanji for 「やま」 (mountain):", []string{"山", "川", "石", "田"}, 0, "N5", -2.0},
		{"Select the correct kanji for 「かわ」 (river):", []string{"山", "川", "水", "林"}, 1, "N5", -1.9},
		{"Select the correct reading of the kanji 「水」:", []string{"ひ (hi)", "つち (tsuchi)", "みず (mizu)", "かね (kane)"}, 2, "N5", -1.8},
		{"Select the correct kanji for 「ひと」 (person):", []string{"入", "八", "大", "人"}, 3, "N5", -2.1},
		{"Select the correct reading of the kanji 「車」:", []string{"くるま (kuruma)", "でんしゃ (densha)", "じてんしゃ (jitensha)", "ふね (fune)"}, 0, "N5", -1.7},
		{"Select the correct reading of the kanji 「病院」 (hospital):", []string{"びよういん (biyouin)", "びょういん (byouin)", "えき (eki)", "こうえん (kouen)"}, 1, "N4", -1.0},
		{"Select the correct kanji for 「しんぶん」 (newspaper):", []string{"新文", "聞新", "新聞", "親分"}, 2, "N4", -0.9},
		{"Select the correct reading of the kanji 「地下鉄」 (subway):", []string{"ちかどう (chikadou)", "じしん (jishin)", "でんしゃ (densha)", "ちかてつ (chikatetsu)"}, 3, "N4", -1.1},
		{"Select the correct kanji for 「しゃしん」 (photo):", []string{"写真", "写真", "真写", "新写"}, 1, "N4", -1.2},
		{"Select the correct reading of the kanji 「技術」 (technology):", []string{"ぎじゅつ (gijutsu)", "びじゅつ (bijutsu)", "かがく (kagaku)", "ほうほう (houhou)"}, 0, "N3", 0.0},
		{"Select the correct kanji for 「けいけん」 (experience):", []string{"径見", "経験", "経件", "景験"}, 1, "N3", 0.1},
		{"Select the correct reading of the kanji 「法律」 (law):", []string{"きそく (kisoku)", "けんぽう (kenpou)", "ほうりつ (houritsu)", "せいじ (seiji)"}, 2, "N3", -0.1},
		{"Select the correct kanji for 「かんきょう」 (environment):", []string{"関係", "状況", "背景", "環境"}, 3, "N3", 0.2},
		{"Select the correct reading of the kanji 「歴史」 (history):", []string{"れきし (rekishi)", "れきしん (rekishin)", "りれき (rireki)", "きろく (kiroku)"}, 0, "N3", -0.2},
		{"Select the correct kanji for 「きじゅん」 (standard):", []string{"基準", "規準", "規則", "規格"}, 0, "N2", 1.0},
		{"Select the correct reading of the kanji 「組織」 (organization):", []string{"くみたて (kumitate)", "そしき (soshiki)", "こうぞう (kouzou)", "けいかく (keikaku)"}, 1, "N2", 0.9},
		{"Select the correct kanji for 「ふきゅう」 (diffusion / spread):", []string{"普通", "分配", "普及", "発展"}, 2, "N2", 1.1},
		{"Select the correct reading of the kanji 「資源」 (resources):", []string{"げんりょう (genryou)", "さんぎょう (sangyou)", "ざいりょう (zairyou)", "しげん (shigen)"}, 3, "N2", 0.8},
		{"Select the correct kanji for 「ていきょう」 (offer / provision):", []string{"提供", "提案", "提出", "提示"}, 0, "N2", 1.2},
		{"Select the correct reading of the kanji 「権利」 (rights):", []string{"けんげん (kengen)", "けんり (kenri)", "ぎむ (gimu)", "しゅちょう (shuchou)"}, 1, "N2", 1.3},
	}

	for _, k := range kanjiItems {
		items = append(items, Item{
			Domain:      "kanji",
			JLPTLevel:   k.Level,
			DifficultyB: k.Difficulty,
			Content: ItemContent{
				Question:     k.Question,
				Choices:      k.Choices,
				CorrectIndex: k.CorrectIndex,
			},
		})
	}

	// 3. Grammar Items (20 items, distributed N5 to N2)
	grammarItems := []struct {
		Question     string
		Choices      []string
		CorrectIndex int
		Level        string
		Difficulty   float64
	}{
		{"Select the correct particle: 私はりんご ___ 食べます。", []string{"を (wo)", "が (ga)", "に (ni)", "で (de)"}, 0, "N5", -2.0},
		{"Select the correct particle: 図書館 ___ 本を読みます。", []string{"へ (he)", "で (de)", "に (ni)", "を (wo)"}, 1, "N5", -1.9},
		{"Select the correct particle: 机の上 ___ 猫がいます。", []string{"が (ga)", "を (wo)", "に (ni)", "で (de)"}, 2, "N5", -1.8},
		{"Select the correct particle: これは私 ___ 本です。", []string{"は (wa)", "が (ga)", "も (mo)", "の (no)"}, 3, "N5", -2.1},
		{"Select the correct particle: 明日京都 ___ 行きます。", []string{"へ (he)", "で (de)", "を (wo)", "から (kara)"}, 0, "N5", -1.7},
		{"Choose the correct form: ここでタバコを ___ ください。", []string{"吸わなくて (suwanakute)", "吸わないで (suwanaide)", "吸うの (suu no)", "吸うな (suu na)"}, 1, "N4", -1.0},
		{"Select the correct grammar construct: 彼は日本語が少ししか ___ 。", []string{"話します (hanashimasu)", "話せます (hanasemasu)", "話せません (hanasemasen)", "話す (hanasu)"}, 2, "N4", -0.9},
		{"Select the correct particle: 姉 ___ ピアノを教えてもらいました。", []string{"を (wo)", "が (ga)", "で (de)", "に (ni)"}, 3, "N4", -1.1},
		{"Choose the correct form: 雨が ___ そうです。", []string{"降り (furi)", "降る (furu)", "降って (futte)", "降らない (furanai)"}, 0, "N4", -1.2},
		{"Select the correct grammar structure: 先生、この本を ___ いただけませんか。", []string{"貸して (kashite)", "お貸し (okashi)", "貸す (kasu)", "貸されて (kasarete)"}, 0, "N3", 0.0},
		{"Select the correct phrase: 彼はまるで子供の ___ 泣いている。", []string{"そうだ (sou da)", "ようだ (you da)", "みたい (mitai)", "らしい (rashii)"}, 1, "N3", 0.1},
		{"Select the correct construct: 疲れたときは ___ に限る。", []string{"寝て (nete)", "寝た (neta)", "寝る (neru)", "寝ない (nenai)"}, 2, "N3", -0.1},
		{"Select the correct phrase: 地震 ___ 電車が止まりました。", []string{"ので (node)", "から (kara)", "ため (tame)", "によって (ni yotte)"}, 3, "N3", 0.2},
		{"Select the correct structure: 日本に来た ___ は、日本語を話したい。", []string{"からには (kara ni wa)", "わけには (wake ni wa)", "ついでに (tsuide ni)", "かわりに (kawari ni)"}, 0, "N2", 1.0},
		{"Select the correct grammar: 試験の結果に ___ 一喜一憂するな。", []string{"ついて (tsuite)", "よって (yotte)", "対して (taishite)", "伴って (tomonatte)"}, 1, "N2", 0.9},
		{"Select the correct structure: 彼女の歌声は聞く人を感動させ ___ 。", []string{"えない (enai)", "ないではいられない (naide wa irarenai)", "ずにはおかない (zu ni wa okanai)", "かねない (kanenai)"}, 2, "N2", 1.1},
		{"Select the correct phrase: 知っている ___ 、彼に聞いてみます。", []string{"わけがない (wake ga nai)", "わけにはいかない (wake ni wa ikanai)", "わけではない (wake de wa nai)", "かぎり (kagiri)"}, 3, "N2", 0.8},
		{"Select the correct construct: 薬を飲み ___ 、一向に良くならない。", []string{"つつも (tsutsu mo)", "ながらも (nagara mo)", "つつある (tsutsu aru)", "がてら (gatera)"}, 0, "N2", 1.2},
		{"Select the correct phrase: 天候 ___ 、イベントは中止になります。", []string{"により (ni yori)", "次第で (shidai de)", "を問わず (wo towazu)", "にかけては (ni kakete wa)"}, 1, "N2", 1.3},
		{"Select the correct construct: 彼は学者 ___ 優れた人物だ。", []string{"として (toshite)", "にとっては (ni totte wa)", "にしては (ni shite wa)", "とともに (to tomo ni)"}, 0, "N3", -0.2},
	}

	for _, g := range grammarItems {
		items = append(items, Item{
			Domain:      "grammar",
			JLPTLevel:   g.Level,
			DifficultyB: g.Difficulty,
			Content: ItemContent{
				Question:     g.Question,
				Choices:      g.Choices,
				CorrectIndex: g.CorrectIndex,
			},
		})
	}

	// 4. Kana (Hiragana & Katakana) Items (20 items, N5 level, lower difficulty ~ -3.0)
	kanaItems := []struct {
		Question     string
		Choices      []string
		CorrectIndex int
		Difficulty   float64
	}{
		{"What is the correct Romaji reading for the Hiragana character 「あ」?", []string{"o", "a", "u", "e"}, 1, -3.1},
		{"What is the correct Romaji reading for the Hiragana character 「か」?", []string{"ka", "ta", "sa", "na"}, 0, -3.0},
		{"What is the correct Romaji reading for the Hiragana character 「し」?", []string{"chi", "tsu", "shi", "hi"}, 2, -2.9},
		{"What is the correct Romaji reading for the Hiragana character 「つ」?", []string{"su", "tsu", "tu", "chi"}, 1, -2.8},
		{"What is the correct Romaji reading for the Hiragana character 「ね」?", []string{"re", "wa", "ne", "me"}, 2, -2.9},
		{"What is the correct Romaji reading for the Hiragana character 「は」?", []string{"ha", "ho", "ma", "ke"}, 0, -3.0},
		{"What is the correct Romaji reading for the Hiragana character 「よ」?", []string{"yu", "yo", "ya", "o"}, 1, -2.9},
		{"What is the correct Romaji reading for the Hiragana character 「ん」?", []string{"n", "m", "u", "o"}, 0, -3.2},
		{"What is the correct Romaji reading for the Katakana character 「ア」?", []string{"o", "a", "u", "i"}, 1, -3.1},
		{"What is the correct Romaji reading for the Katakana character 「カ」?", []string{"ka", "ga", "ki", "ku"}, 0, -3.0},
		{"What is the correct Romaji reading for the Katakana character 「シ」?", []string{"shi", "tsu", "so", "n"}, 0, -2.8},
		{"What is the correct Romaji reading for the Katakana character 「ツ」?", []string{"shi", "tsu", "so", "n"}, 1, -2.7},
		{"What is the correct Romaji reading for the Katakana character 「ネ」?", []string{"nu", "ne", "re", "me"}, 1, -2.9},
		{"What is the correct Romaji reading for the Katakana character 「ハ」?", []string{"ha", "ba", "pa", "ho"}, 0, -3.0},
		{"What is the correct Romaji reading for the Katakana character 「ヨ」?", []string{"yo", "ko", "ro", "yu"}, 0, -2.9},
		{"What is the correct Romaji reading for the Katakana character 「ン」?", []string{"so", "n", "shi", "tsu"}, 1, -2.8},
		{"What is the correct reading for the word 「すし」?", []string{"sashi", "sushi", "sose", "suse"}, 1, -3.0},
		{"What is the correct reading for the word 「てんぷら」?", []string{"tempura", "tamago", "tonkatsu", "takoyaki"}, 0, -2.9},
		{"What is the correct reading for the word 「さくら」?", []string{"sakana", "sakura", "samurai", "sayonara"}, 1, -3.1},
		{"What is the correct reading for the Katakana word 「カメラ」?", []string{"kamera", "karera", "katachi", "kanojo"}, 0, -2.8},
	}

	for _, k := range kanaItems {
		items = append(items, Item{
			Domain:      "kana",
			JLPTLevel:   "N5",
			DifficultyB: k.Difficulty,
			Content: ItemContent{
				Question:     k.Question,
				Choices:      k.Choices,
				CorrectIndex: k.CorrectIndex,
			},
		})
	}

	return db.SeedItems(items)
}

