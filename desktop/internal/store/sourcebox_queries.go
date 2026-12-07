package store

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
)

type SourceboxActionSearchFilters struct {
	Type                     string
	Category                 string
	State                    string
	StartFrom                string
	StartTo                  string
	EndFrom                  string
	EndTo                    string
	Query                    string
	SearchAllTextFields      bool
	ExcludeTimerHabit        bool
	RecommendedTable         string
	SortField                string
	SortAscending            bool
	SortFallbackToCreateTime bool
	SortHabitIndex           bool
	RequireHabitDefinition   bool
	RandomOrder              bool
}

type SourceboxTimerDailyStatistic struct {
	Date         string
	WorkMinutes  int64
	BreakMinutes int64
}

const effectiveSourceboxActionsCTE = `
WITH latest_action_change AS (
  SELECT entity_id, MAX(id) AS pending_id
  FROM sourcebox_pending_changes
  WHERE entity='action' AND operation IN ('save','delete','habit-save','habit-delete')
  GROUP BY entity_id
),
effective_actions AS (
  SELECT a.id, a.name, a.type, a.state, a.category, a.labels, a.remark,
    a.start_at, a.end_at, a.duration, a.device, a.create_time, a.action_index
  FROM sourcebox_actions a
  LEFT JOIN latest_action_change l ON l.entity_id=a.id
  WHERE l.pending_id IS NULL
  UNION ALL
  SELECT p.id, p.name, p.type, p.state, p.category, p.labels, p.remark,
    p.start_at, p.end_at, p.duration, p.device, p.create_time, p.action_index
  FROM latest_action_change l
  JOIN sourcebox_pending_changes c ON c.id=l.pending_id AND c.operation IN ('save','habit-save')
  JOIN sourcebox_pending_actions p ON p.pending_id=c.id
)
`

func (s *Store) SearchSourceboxActions(
	filters SourceboxActionSearchFilters, limit, offset int,
) ([]SourceboxActionSummary, int, error) {
	if err := s.validatePendingSourceboxActionChanges(); err != nil {
		return nil, 0, err
	}
	where, args := sourceboxActionSearchWhere(filters)
	whereSQL := strings.Join(where, " AND ")
	if whereSQL == "" {
		whereSQL = "1=1"
	}

	var total int
	countQuery := effectiveSourceboxActionsCTE + " SELECT COUNT(*) FROM effective_actions WHERE " + whereSQL
	if err := s.db.QueryRow(countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	orderSQL := sourceboxActionSearchOrder(filters)
	query := effectiveSourceboxActionsCTE + `
SELECT id,name,type,state,COALESCE(category,''),COALESCE(labels,''),COALESCE(remark,''),
COALESCE(start_at,''),COALESCE(end_at,''),COALESCE(duration,0),COALESCE(device,''),COALESCE(create_time,'')
FROM effective_actions WHERE ` + whereSQL + ` ORDER BY ` + orderSQL
	queryArgs := append([]any(nil), args...)
	if limit > 0 {
		query += " LIMIT ? OFFSET ?"
		queryArgs = append(queryArgs, limit, max(0, offset))
	} else if offset > 0 {
		query += " LIMIT -1 OFFSET ?"
		queryArgs = append(queryArgs, offset)
	}
	rows, err := s.db.Query(query, queryArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	actions, err := scanSourceboxActionSummaries(rows)
	if err != nil {
		return nil, 0, err
	}
	return actions, total, nil
}

func (s *Store) validatePendingSourceboxActionChanges() error {
	var pendingID int64
	var entityID, operation string
	err := s.db.QueryRow(`SELECT c.id,c.entity_id,c.operation
FROM sourcebox_pending_changes c
LEFT JOIN sourcebox_pending_actions p ON p.pending_id=c.id
LEFT JOIN sourcebox_pending_habits h ON h.pending_id=c.id
LEFT JOIN sourcebox_pending_checklists k ON k.pending_id=c.id
WHERE c.entity='action' AND (
  c.operation NOT IN ('save','delete','habit-save','habit-delete','habit-value') OR
  (c.operation IN ('save','habit-save','habit-delete') AND (p.pending_id IS NULL OR p.id!=c.entity_id)) OR
  (c.operation='habit-save' AND h.pending_id IS NULL) OR
  (c.operation='habit-value' AND k.pending_id IS NULL)
)
ORDER BY c.id LIMIT 1`).Scan(&pendingID, &entityID, &operation)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	if operation == "save" || operation == "habit-save" || operation == "habit-delete" {
		return fmt.Errorf("pending action save %d (%s) has invalid action fields", pendingID, entityID)
	}
	return fmt.Errorf("unsupported pending operation action/%s", operation)
}

func (s *Store) ListSourceboxActionSearchOptions(actionType, field string) ([]string, error) {
	if field != "category" && field != "state" {
		return nil, fmt.Errorf("unsupported action search option %q", field)
	}
	where := "type NOT IN ('timer','habit')"
	args := []any{}
	if actionType != "" {
		where = "type=?"
		args = append(args, actionType)
	}
	rows, err := s.db.Query(effectiveSourceboxActionsCTE+`
SELECT DISTINCT `+field+` FROM effective_actions
WHERE `+where+` AND `+field+` IS NOT NULL AND TRIM(`+field+`)!=''
ORDER BY `+field, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	options := make([]string, 0)
	for rows.Next() {
		var option string
		if err := rows.Scan(&option); err != nil {
			return nil, err
		}
		options = append(options, option)
	}
	return options, rows.Err()
}

func (s *Store) ListSourceboxHabits(query, state string) ([]SourceboxHabitRecord, error) {
	actions, _, err := s.SearchSourceboxActions(SourceboxActionSearchFilters{
		Type: "habit", State: state, Query: query, SortHabitIndex: true,
		RequireHabitDefinition: true,
	}, 0, 0)
	if err != nil {
		return nil, err
	}
	habits := make([]SourceboxHabitRecord, 0, len(actions))
	for _, action := range actions {
		record, err := s.GetSourceboxHabitRecord(action.ID)
		if err != nil {
			return nil, err
		}
		habits = append(habits, record)
	}
	return habits, nil
}

func (s *Store) SourceboxHabitDefinitionsNeedSync() (bool, error) {
	var missing bool
	err := s.db.QueryRow(`SELECT EXISTS (
SELECT 1 FROM sourcebox_actions a
WHERE a.type='habit' AND NOT EXISTS (
  SELECT 1 FROM sourcebox_habits h WHERE h.action_id=a.id
)
)`).Scan(&missing)
	return missing, err
}

func (s *Store) GetSourceboxHabitRecord(actionID string) (SourceboxHabitRecord, error) {
	action, err := s.GetSourceboxAction(actionID)
	if err != nil {
		return SourceboxHabitRecord{}, err
	}
	if action.Type != "habit" {
		return SourceboxHabitRecord{}, fmt.Errorf("action %q is not a habit", actionID)
	}
	habit, err := readSourceboxHabit(s.db, actionID)
	if err != nil {
		return SourceboxHabitRecord{}, fmt.Errorf("load habit definition %q: %w", actionID, err)
	}
	checklists, err := s.ListSourceboxChecklists(actionID)
	if err != nil {
		return SourceboxHabitRecord{}, err
	}
	return SourceboxHabitRecord{Action: action, Habit: habit, Checklists: checklists}, nil
}

func (s *Store) ListSourceboxTimerDailyStatistics(actionID string) ([]SourceboxTimerDailyStatistic, error) {
	if strings.TrimSpace(actionID) == "" {
		return []SourceboxTimerDailyStatistic{}, nil
	}
	action, err := s.GetSourceboxAction(actionID)
	if err != nil {
		if err == sql.ErrNoRows {
			return []SourceboxTimerDailyStatistic{}, nil
		}
		return nil, err
	}
	if action.Type != "timer" || !validSourceboxTimerRule(action.Remark) {
		return []SourceboxTimerDailyStatistic{}, nil
	}

	rows, err := s.db.Query(`SELECT substr(create_time,1,10),
SUM(CASE WHEN content='work' THEN current_value ELSE 0 END),
SUM(CASE WHEN content='break' THEN current_value ELSE 0 END)
FROM sourcebox_checklists
WHERE action_id=? AND content IN ('work','break')
AND create_time IS NOT NULL AND TRIM(create_time)!=''
GROUP BY substr(create_time,1,10)
ORDER BY substr(create_time,1,10) DESC`, actionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	statistics := make([]SourceboxTimerDailyStatistic, 0)
	for rows.Next() {
		var statistic SourceboxTimerDailyStatistic
		if err := rows.Scan(&statistic.Date, &statistic.WorkMinutes, &statistic.BreakMinutes); err != nil {
			return nil, err
		}
		statistics = append(statistics, statistic)
	}
	return statistics, rows.Err()
}

func validSourceboxTimerRule(remark *string) bool {
	if remark == nil {
		return false
	}
	values := make(map[string]int)
	for _, field := range strings.Split(*remark, ";") {
		key, value, ok := strings.Cut(field, ":")
		if !ok {
			continue
		}
		minutes, err := strconv.Atoi(strings.TrimSpace(value))
		if err == nil {
			values[strings.TrimSpace(key)] = minutes
		}
	}
	for _, key := range []string{"work", "break"} {
		if values[key] < 1 || values[key] > 240 {
			return false
		}
	}
	return true
}

func (s *Store) SearchSourceboxCommands(query string, recommendedOnly bool) ([]SourceboxCommand, error) {
	where := make([]string, 0, 2)
	args := make([]any, 0, 4)
	if query = strings.TrimSpace(query); query != "" {
		pattern := "%" + escapeLike(query) + "%"
		where = append(where, `(cmd LIKE ? ESCAPE '\' COLLATE NOCASE OR
COALESCE(alias,'') LIKE ? ESCAPE '\' COLLATE NOCASE OR
COALESCE(tags,'') LIKE ? ESCAPE '\' COLLATE NOCASE OR
COALESCE(remark,'') LIKE ? ESCAPE '\' COLLATE NOCASE)`)
		args = append(args, pattern, pattern, pattern, pattern)
	}
	if recommendedOnly {
		where = append(where, `EXISTS (
SELECT 1 FROM sourcebox_recommendations r
WHERE r.table_name='command_record' AND r.data_id=sourcebox_commands.id AND r.deleted=0
)`)
	}
	querySQL := `SELECT id,cmd,alias,tags,remark,frequency,create_time,update_time
FROM sourcebox_commands`
	if len(where) != 0 {
		querySQL += " WHERE " + strings.Join(where, " AND ")
	}
	querySQL += ` ORDER BY COALESCE(create_time,'') DESC,id DESC`
	if strings.TrimSpace(query) == "" {
		querySQL += " LIMIT 500"
	}
	rows, err := s.db.Query(querySQL, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	commands := make([]SourceboxCommand, 0)
	for rows.Next() {
		var command SourceboxCommand
		var id, alias, remark, createTime, updateTime sql.NullString
		var tags string
		var frequency sql.NullInt64
		if err := rows.Scan(&id, &command.Cmd, &alias, &tags, &remark, &frequency, &createTime, &updateTime); err != nil {
			return nil, err
		}
		command.ID = nullableStringPointer(id)
		command.Alias = nullableStringPointer(alias)
		command.Tags = splitCommandTags(tags)
		command.Remark = nullableStringPointer(remark)
		command.Frequency = nullableIntPointer(frequency)
		command.CreateTime = nullableStringPointer(createTime)
		command.UpdateTime = nullableStringPointer(updateTime)
		commands = append(commands, command)
	}
	return commands, rows.Err()
}

func sourceboxActionSearchWhere(filters SourceboxActionSearchFilters) ([]string, []any) {
	where := make([]string, 0, 12)
	args := make([]any, 0, 12)
	if filters.Type != "" {
		where = append(where, "type=?")
		args = append(args, filters.Type)
	} else if filters.ExcludeTimerHabit {
		where = append(where, "type NOT IN ('timer','habit')")
	}
	if filters.Category != "" {
		where = append(where, "category=?")
		args = append(args, filters.Category)
	}
	if filters.State != "" {
		where = append(where, "state=?")
		args = append(args, filters.State)
	}
	for _, filter := range []struct {
		column string
		value  string
		op     string
	}{
		{column: "start_at", value: filters.StartFrom, op: ">="},
		{column: "start_at", value: filters.StartTo, op: "<="},
		{column: "end_at", value: filters.EndFrom, op: ">="},
		{column: "end_at", value: filters.EndTo, op: "<="},
	} {
		if filter.value != "" {
			where = append(where, "substr(COALESCE("+filter.column+",''),1,10) "+filter.op+" ?")
			args = append(args, filter.value)
		}
	}
	if query := strings.TrimSpace(filters.Query); query != "" {
		column := "name"
		if strings.HasPrefix(query, "#") {
			column, query = "labels", strings.TrimPrefix(query, "#")
		} else if filters.SearchAllTextFields {
			pattern := "%" + escapeLike(query) + "%"
			where = append(where, `(name LIKE ? ESCAPE '\' COLLATE NOCASE OR
COALESCE(remark,'') LIKE ? ESCAPE '\' COLLATE NOCASE OR
COALESCE(category,'') LIKE ? ESCAPE '\' COLLATE NOCASE OR
COALESCE(labels,'') LIKE ? ESCAPE '\' COLLATE NOCASE)`)
			args = append(args, pattern, pattern, pattern, pattern)
			query = ""
		}
		if query != "" {
			where = append(where, "COALESCE("+column+",'') LIKE ? ESCAPE '\\' COLLATE NOCASE")
			args = append(args, "%"+escapeLike(query)+"%")
		}
	}
	if filters.RecommendedTable != "" {
		where = append(where, `EXISTS (
SELECT 1 FROM sourcebox_recommendations r
WHERE r.table_name=? AND r.data_id=effective_actions.id AND r.deleted=0
)`)
		args = append(args, filters.RecommendedTable)
	}
	if filters.RequireHabitDefinition {
		where = append(where, `EXISTS (
SELECT 1 FROM sourcebox_habits h WHERE h.action_id=effective_actions.id
)`)
	}
	return where, args
}

func sourceboxActionSearchOrder(filters SourceboxActionSearchFilters) string {
	if filters.RandomOrder {
		return "RANDOM()"
	}
	if filters.SortHabitIndex {
		return `CASE WHEN TRIM(COALESCE(action_index,''))='' THEN 1 ELSE 0 END,
CASE WHEN TRIM(COALESCE(action_index,'')) GLOB '[0-9]*' THEN CAST(action_index AS INTEGER) END,
action_index COLLATE NOCASE,name COLLATE NOCASE,id`
	}
	direction := "DESC"
	if filters.SortAscending {
		direction = "ASC"
	}
	if filters.SortFallbackToCreateTime && filters.SortField != "createTime" {
		return "COALESCE(NULLIF(start_at,''),create_time,'') " + direction + ", start_at DESC, id"
	}
	primary, secondary := "start_at", "create_time"
	if filters.SortField == "createTime" {
		primary, secondary = "create_time", "start_at"
	}
	return "CASE WHEN TRIM(COALESCE(" + primary + ",''))='' THEN 1 ELSE 0 END, " +
		primary + " " + direction + ", " + secondary + " DESC, id"
}

func readSourceboxHabit(db *sql.DB, actionID string) (SourceboxHabit, error) {
	var habit SourceboxHabit
	var id, foundActionID, note, unit, question, targetType, createTime, updateTime sql.NullString
	var freqNum, freqDen, targetValue sql.NullInt64
	err := db.QueryRow(`SELECT id,action_id,category,note,unit,freq_num,freq_den,question,target_value,target_type,
create_time,update_time FROM sourcebox_habits WHERE action_id=? ORDER BY create_time DESC LIMIT 1`,
		actionID).Scan(&id, &foundActionID, &habit.Category, &note, &unit, &freqNum, &freqDen,
		&question, &targetValue, &targetType, &createTime, &updateTime)
	if err != nil {
		return habit, err
	}
	habit.ID, habit.ActionID = nullableString(id), nullableString(foundActionID)
	habit.Note, habit.Unit, habit.Question = nullableString(note), nullableString(unit), nullableString(question)
	habit.TargetType, habit.CreateTime, habit.UpdateTime = nullableString(targetType),
		nullableString(createTime), nullableString(updateTime)
	habit.FreqNum, habit.FreqDen, habit.TargetValue =
		nullableInt(freqNum), nullableInt(freqDen), nullableInt(targetValue)
	return habit, nil
}

func scanSourceboxActionSummaries(rows *sql.Rows) ([]SourceboxActionSummary, error) {
	actions := make([]SourceboxActionSummary, 0)
	for rows.Next() {
		var action SourceboxActionSummary
		if err := rows.Scan(&action.ID, &action.Name, &action.Type, &action.State, &action.Category,
			&action.Labels, &action.Remark, &action.Start, &action.End, &action.Duration,
			&action.Device, &action.CreateTime); err != nil {
			return nil, err
		}
		actions = append(actions, action)
	}
	return actions, rows.Err()
}

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func nullableStringPointer(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}

func nullableIntPointer(value sql.NullInt64) *int {
	if !value.Valid {
		return nil
	}
	converted := int(value.Int64)
	return &converted
}
