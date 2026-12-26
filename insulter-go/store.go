package main

import (
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

type config struct {
	Owner, Announce        int64
	Jokes                  []int64
	Kind, Morning, Yes, No []string
	Help, Limit            string
	Prompts                map[string]string
}

type state struct {
	cfg       config
	groups    map[int64]bool // value is kind mode
	active    map[int64]time.Time
	words     []string
	recent    []string
	match     *regexp.Regexp
	originals map[string]string
	dir       string
	db        *sql.DB
}

func readCSV(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	var a []string
	for _, row := range rows {
		for _, s := range row {
			if strings.TrimSpace(s) != "" {
				a = append(a, s)
			}
		}
	}
	return a, nil
}

// Write a single row like the original CSV writer. Publish only a complete file.
func saveCSV(path string, row []string) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".csv-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	w := csv.NewWriter(f)
	err = w.Write(row)
	w.Flush()
	if err == nil {
		err = w.Error()
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func load(dir, settings string) (*state, error) {
	s := &state{dir: dir, groups: map[int64]bool{}, active: map[int64]time.Time{}}
	raw, err := os.ReadFile(settings)
	if err != nil {
		return nil, err
	}
	c := &s.cfg
	if json.Unmarshal(raw, c) != nil || c.Owner == 0 || c.Announce == 0 || len(c.Jokes) == 0 || len(c.Kind) == 0 || len(c.Yes) == 0 || len(c.No) == 0 || len(c.Morning) == 0 || len(c.Prompts) != 3 || c.Help == "" || c.Limit == "" {
		return nil, errors.New("invalid settings")
	}
	for _, id := range c.Jokes {
		s.active[id] = time.Now()
	}
	ids, err := readCSV(filepath.Join(dir, "list_of_groups.csv"))
	if err != nil {
		return nil, err
	}
	for _, v := range ids {
		id, e := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
		if e != nil {
			return nil, errors.New("invalid group ID")
		}
		s.groups[id] = false
	}
	s.words, err = readCSV(filepath.Join(dir, "list_of_insults.csv"))
	if err != nil {
		return nil, err
	}
	if len(s.words) == 0 {
		return nil, errors.New("empty dictionary")
	}
	s.rebuild()
	path, err := filepath.Abs(filepath.Join(dir, "joke_collector_bot/data/jokes.db"))
	if err != nil {
		return nil, err
	}
	// SQLite URI paths on Windows need a slash before the drive letter.
	if filepath.VolumeName(path) != "" {
		path = "/" + path
	}
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(path)}
	db, err := sql.Open("sqlite", u.String()+"?mode=rw&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	for _, q := range []string{"SELECT id,text FROM jokes LIMIT 0", "SELECT chat_id,joke_id FROM sent_logs LIMIT 0"} {
		if _, err = db.Exec(q); err != nil {
			db.Close()
			return nil, err
		}
	}
	s.db = db
	return s, nil
}

func (s *state) register(id int64) error {
	if _, ok := s.groups[id]; ok {
		return nil
	}
	row := []string{strconv.FormatInt(id, 10)}
	for k := range s.groups {
		row = append(row, strconv.FormatInt(k, 10))
	}
	if err := saveCSV(filepath.Join(s.dir, "list_of_groups.csv"), row); err != nil {
		return err
	}
	s.groups[id] = false
	return nil
}

var letter = regexp.MustCompile("[a-zA-Zа-яА-ЯёЁ]")

func valid(word string) bool { return utf8.RuneCountInString(word) >= 3 && letter.MatchString(word) }

const boundary = "a-zа-яё0-9_"

func (s *state) rebuild() {
	s.originals = make(map[string]string)
	var alts []string
	for _, word := range s.words {
		w := strings.TrimSpace(word)
		if !valid(w) {
			continue
		}
		key := strings.ToLower(strings.Trim(w, " !?.,:;\"'"))
		if _, ok := s.originals[key]; key == "" || ok {
			continue
		}
		s.originals[key] = w
		alts = append(alts, regexp.QuoteMeta(key))
	}
	s.match = nil
	if len(alts) > 0 {
		s.match = regexp.MustCompile("(^|[^" + boundary + "])(" + strings.Join(alts, "|") + ")($|[^" + boundary + "])")
		s.match.Longest()
	}
}
func (s *state) add(w string) string {
	if !valid(w) {
		return "Оскорбление должно содержать минимум 3 символа (буквы).\nПример: добавить оскорбление дурачок"
	}
	for _, v := range s.words {
		if strings.EqualFold(w, strings.TrimSpace(v)) {
			return fmt.Sprintf("Оскорбление '%s' уже есть в списке!", w)
		}
	}
	next := append(s.words, w)
	if saveCSV(filepath.Join(s.dir, "list_of_insults.csv"), next) != nil {
		return "Не удалось сохранить оскорбление. Попробуй позже."
	}
	s.words = next
	s.rebuild()
	return "Спасибо, " + w + ", я пополнил свой словарный запас"
}

func pick(a []string) string { return a[rand.IntN(len(a))] }
func (s *state) choose() string {
	if len(s.recent) >= max(1, len(s.words)-20) {
		s.recent = nil
	}
	word := pick(s.words)
	for i := 0; i < 5 && slices.Contains(s.recent, word); i++ {
		word = pick(s.words)
	}
	s.recent = append(s.recent, word)
	return word
}
