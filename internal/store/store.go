package store

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"local-reminder/internal/holiday"
	"local-reminder/internal/model"
)

const (
	plansFile    = "plans.json"
	logsFile     = "reminders.jsonl"
	holidaysFile = "holidays.json"
	settingsFile = "settings.json"
	lockDir      = ".store.lock"

	// MaxLogsPerPlan 每个提醒最多保留的通知记录条数
	MaxLogsPerPlan = 50
)

// Store 基于本地文件的存储，所有数据都在一个目录内
type Store struct {
	dir string
}

// Open 打开（必要时创建）数据目录
func Open(dir string) (*Store, error) {
	if dir == "" {
		return nil, fmt.Errorf("数据目录不能为空")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("创建数据目录失败: %w", err)
	}
	return &Store{dir: dir}, nil
}

// Dir 数据目录
func (s *Store) Dir() string { return s.dir }

func (s *Store) plansPath() string    { return filepath.Join(s.dir, plansFile) }
func (s *Store) logsPath() string     { return filepath.Join(s.dir, logsFile) }
func (s *Store) holidaysPath() string { return filepath.Join(s.dir, holidaysFile) }
func (s *Store) settingsPath() string { return filepath.Join(s.dir, settingsFile) }

// Read 读取全部计划，同时返回文件内容哈希，用于判断文件是否被外部修改
func (s *Store) Read() (*model.DB, string, error) {
	b, err := os.ReadFile(s.plansPath())
	if err != nil {
		if os.IsNotExist(err) {
			return &model.DB{Plans: []*model.Plan{}}, hashOf(nil), nil
		}
		return nil, "", fmt.Errorf("读取 %s 失败: %w", s.plansPath(), err)
	}
	db := &model.DB{}
	if strings.TrimSpace(string(b)) != "" {
		if err := json.Unmarshal(b, db); err != nil {
			return nil, "", fmt.Errorf("解析 %s 失败: %w", s.plansPath(), err)
		}
	}
	if db.Plans == nil {
		db.Plans = []*model.Plan{}
	}
	if db.Webhooks == nil {
		db.Webhooks = []*model.Webhook{}
	}
	return db, hashOf(b), nil
}

// Mutate 加锁读取、修改并原子写回，fn 返回 true 表示有变更
func (s *Store) Mutate(fn func(db *model.DB) bool) (string, error) {
	unlock, err := s.lock()
	if err != nil {
		return "", err
	}
	defer unlock()

	db, _, err := s.Read()
	if err != nil {
		return "", err
	}
	if !fn(db) {
		return "", nil
	}
	return s.write(db)
}

func (s *Store) write(db *model.DB) (string, error) {
	b, err := json.MarshalIndent(db, "", "  ")
	if err != nil {
		return "", err
	}
	if err := s.writeAtomic(s.plansPath(), b); err != nil {
		return "", err
	}
	return hashOf(b), nil
}

// writeAtomic 先写临时文件再重命名，保证跨平台原子替换
func (s *Store) writeAtomic(path string, b []byte) error {
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("写入临时文件失败: %w", err)
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("写入临时文件失败: %w", err)
	}
	if err := f.Sync(); err != nil {
		f.Close()
		os.Remove(tmp)
		return fmt.Errorf("同步临时文件失败: %w", err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return fmt.Errorf("替换 %s 失败: %w", path, err)
	}
	return nil
}

// ReadHolidays 读取本地节假日缓存，不存在时返回 nil
func (s *Store) ReadHolidays() (*holiday.Calendar, error) {
	b, err := os.ReadFile(s.holidaysPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("读取节假日缓存失败: %w", err)
	}
	var c holiday.Calendar
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("解析节假日缓存失败: %w", err)
	}
	if c.Entries == nil {
		c.Entries = make(map[string]string)
	}
	return &c, nil
}

// WriteHolidays 写入节假日缓存
func (s *Store) WriteHolidays(c *holiday.Calendar) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	return s.writeAtomic(s.holidaysPath(), b)
}

// ReadSettings 读取用户设置，文件不存在或非法时返回默认中文
func (s *Store) ReadSettings() model.Settings {
	st := model.Settings{Language: "zh"}
	b, err := os.ReadFile(s.settingsPath())
	if err != nil {
		return st
	}
	var loaded model.Settings
	if json.Unmarshal(b, &loaded) == nil && (loaded.Language == "zh" || loaded.Language == "en") {
		st.Language = loaded.Language
	}
	return st
}

// WriteSettings 写入用户设置
func (s *Store) WriteSettings(st model.Settings) error {
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	unlock, err := s.lock()
	if err != nil {
		return err
	}
	defer unlock()
	return s.writeAtomic(s.settingsPath(), b)
}

// AppendLog 追加一条提醒日志
func (s *Store) AppendLog(entry *model.LogEntry) error {
	return s.AppendLogs([]*model.LogEntry{entry})
}

// AppendLogs 批量追加提醒日志，并为每个提醒只保留最新的 MaxLogsPerPlan 条
func (s *Store) AppendLogs(entries []*model.LogEntry) error {
	if len(entries) == 0 {
		return nil
	}
	existing, err := s.readLogs()
	if err != nil {
		return err
	}

	all := make([]model.LogEntry, 0, len(existing)+len(entries))
	all = append(all, existing...)
	for _, e := range entries {
		if e != nil {
			all = append(all, *e)
		}
	}

	// 统计每个提醒的记录条数，超出上限的部分丢弃最早的记录
	counts := make(map[string]int, len(all))
	for _, e := range all {
		counts[e.PlanID]++
	}
	drop := make(map[string]int, len(counts))
	prune := false
	for id, c := range counts {
		if c > MaxLogsPerPlan {
			drop[id] = c - MaxLogsPerPlan
			prune = true
		}
	}

	var buf bytes.Buffer
	if prune {
		for _, e := range all {
			if drop[e.PlanID] > 0 {
				drop[e.PlanID]--
				continue
			}
			b, err := json.Marshal(e)
			if err != nil {
				return err
			}
			buf.Write(b)
			buf.WriteByte('\n')
		}
		if err := s.writeAtomic(s.logsPath(), buf.Bytes()); err != nil {
			return fmt.Errorf("写入日志失败: %w", err)
		}
		return nil
	}

	// 未超出上限时直接追加，避免整文件重写
	for _, e := range entries {
		if e == nil {
			continue
		}
		b, err := json.Marshal(e)
		if err != nil {
			return err
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	f, err := os.OpenFile(s.logsPath(), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("打开日志文件失败: %w", err)
	}
	defer f.Close()
	if _, err := f.Write(buf.Bytes()); err != nil {
		return fmt.Errorf("写入日志失败: %w", err)
	}
	return nil
}

// readLogs 按文件顺序读取全部日志，跳过损坏的行
func (s *Store) readLogs() ([]model.LogEntry, error) {
	b, err := os.ReadFile(s.logsPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	out := make([]model.LogEntry, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var e model.LogEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// TailLogs 读取最近 limit 条日志
func (s *Store) TailLogs(limit int) ([]model.LogEntry, error) {
	b, err := os.ReadFile(s.logsPath())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) == 1 && lines[0] == "" {
		return nil, nil
	}
	start := 0
	if limit > 0 && len(lines) > limit {
		start = len(lines) - limit
	}
	out := make([]model.LogEntry, 0, len(lines)-start)
	for _, line := range lines[start:] {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var e model.LogEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// lock 使用目录创建的原子性实现跨平台文件锁；异常退出遗留的锁超过 1 分钟后自动清理
func (s *Store) lock() (func(), error) {
	lockPath := filepath.Join(s.dir, lockDir)
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := os.Mkdir(lockPath, 0o755)
		if err == nil {
			return func() { _ = os.Remove(lockPath) }, nil
		}
		if st, statErr := os.Stat(lockPath); statErr == nil && time.Since(st.ModTime()) > time.Minute {
			_ = os.Remove(lockPath)
			continue
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("等待数据文件锁超时: %s", lockPath)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func hashOf(b []byte) string {
	sum := sha1.Sum(b)
	return hex.EncodeToString(sum[:])
}
