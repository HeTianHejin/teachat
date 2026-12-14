package dao

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"

	util "teachat/Util"
	"time"
)

// 自由者团队缓存相关变量
var (
	freelancerTeam     Team
	freelancerTeamOnce sync.Once
	freelancerTeamErr  error
)

// $事业茶团角色
const (
	RoleUnknown = 0 // 未知
	RoleCEO     = 1 // CEO
	RoleCTO     = 2 // CTO
	RoleCMO     = 3 // CMO
	RoleCFO     = 4 // CFO
	RoleTaster  = 5 // 品茶师
)

// 角色名称映射
var RoleNameMap = map[int]string{
	RoleUnknown: "未知",
	RoleCEO:     "CEO",
	RoleCTO:     "CTO",
	RoleCMO:     "CMO",
	RoleCFO:     "CFO",
	RoleTaster:  "品茶师",
}

const (
	TeamIdNone          = 0 // 0
	TeamIdFreelancer    = 1 // 1  系统预设"自由者"$事业茶团团队，系统预设，这是所有注册用户的默认$事业茶团，没有星茶资产
	TeamIdSpaceshipCrew = 2 // 2   飞船茶棚团队，系统预设

	// 见证者角色是类似大观园海棠诗社活动中的李纨社长角色，批准主题、主持活动及裁判"违规"情形，将阻止贾宝玉作西厢记类那种"男女礼教脱轨诗"或者禁止薛蟠那种酒色情诗；
	// 又或者是社团组织的多团队协作任务活动里的老师角色，不过在这茶会里不负责技术方面的审核和评分，所以说"见证"记录事件发生的真实性、合规性。
	// 见证人也是活动进程主持人，类似教堂神父主持婚礼活动，发现不道德的欺瞒情况，例如新郎或者新娘竟然是重婚者之类不符合道德规范的活动将取消或者宣布无效。
	TeamIdVerifier         = 3 // 3 见证者集团第一团队，系统预设，负责批准、许可、见证，不参与资金托管
	TeamIdEscrow           = 4 // 4 托管团队（茶庄），系统预设，负责发行兑换星茶和托管预备金
	TeamIdPublicGovernance = 5 // 5 公共治理团队，系统预设，负责接收罚没星茶

	GroupIdVerifier = 1 // 见证者集团ID，系统预设，由覆盖高中低收入家庭的基础教育工作者团队组成
)

const (
	TeamNatureUnknown      = 0 // 未知/特殊，系统预设团队默认使用
	TeamNatureProfessional = 1 // 职业团队：按行业分类指引填写标签
	TeamNatureAmateur      = 2 // 业余团队：兴趣爱好，标签可自由填写
)

var (
	TeamUUIDSpaceshipCrew    = "dcbe3046-b192-44b6-7afb-bc55817c13a9" // 飞船茶棚团队UUID，预留
	TeamUUIDFreelancer       = "72c06442-2b60-418a-6493-a91bd03ae4k8" // 自由者团队UUID，预留
	TeamUUIDVerifier         = "38be3046-b192-44b6-7afb-bc55817c13c4" // 见证者团队UUID，预留
	TeamUUIDEscrow           = "center-escrow-team-uuid"              // 托管"星茶"团队UUID，预留
	TeamUUIDPublicGovernance = "public-governance-team-uuid"          // 公共治理团队UUID，预留
)

// 从数据库查询获取团队
func GetTeam(teamID int) (Team, error) {
	if teamID == TeamIdNone {
		return Team{}, fmt.Errorf("team not found with id: %d", teamID)
	}

	//5秒超时
	// ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	// defer cancel()

	const query = `SELECT id, uuid, name, mission, founder_id, 
                  created_at, class, nature, abbreviation, logo, is_private, updated_at, deleted_at, tags, primary_industry_tag_id, industry_path 
                  FROM teams WHERE id = $1`

	var team Team
	err := DB.QueryRow(query, teamID).Scan(
		&team.Id, &team.Uuid, &team.Name, &team.Mission,
		&team.FounderId, &team.CreatedAt, &team.Class, &team.Nature,
		&team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.DeletedAt, &team.Tags,
		&team.PrimaryIndustryTagID, &team.IndustryPath,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Team{}, fmt.Errorf("team not found with id: %d", teamID)
		}
		return Team{}, fmt.Errorf("failed to query team: %w", err)
	}

	return team, nil
}

// GetTeamsByIds 根据$事业茶团team_id_slice，获取全部申请加盟的$事业茶团[]team
func GetTeamsByIds(teamIDs []int) ([]Team, error) {
	if len(teamIDs) == 0 {
		return []Team{}, nil
	}

	query := `SELECT id, uuid, name, mission, founder_id, created_at, class, nature,
	          abbreviation, logo, is_private, updated_at, deleted_at, tags, primary_industry_tag_id, industry_path 
	          FROM teams WHERE id = ANY($1) AND deleted_at IS NULL`

	rows, err := DB.Query(query, teamIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	teams := make([]Team, 0, len(teamIDs))
	for rows.Next() {
		var team Team
		if err = rows.Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission,
			&team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation,
			&team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.DeletedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath); err != nil {
			return nil, err
		}
		teams = append(teams, team)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	return teams, nil
}

const (
	TeamClassSpaceship          = 0  //飞船茶棚团队，系统保留
	TeamClassOpen               = 1  //开放式$事业茶团
	TeamClassClose              = 2  // 封闭式$事业茶团
	TeamClassOfflineFamily      = 3  // 亲友团，线下茶会家庭亲友构成监护团队,特殊团队类型，主要用于线下茶会活动的家庭活动监护团队，
	TeamClassOpenDraft          = 10 //开放式草团
	TeamClassCloseDraft         = 20 // 封闭式草团
	TeamClassRejectedOpenDraft  = 31 //已婉拒开放式草团
	TeamClassRejectedCloseDraft = 32 // 已婉拒封闭式草团
)

// Team $事业茶团=同事团队
// 拥有共同目标，或者兴趣爱好/信仰/利益的成员，一个团队最多可以有10个成员。
// 层级关系通过Group结构管理，一个团队仅可以加入一个集团一次，已加入的团队不能再加入其他集团。
// 团队成员通过TeamMember结构管理，团队成员可以是CEO、CTO、CMO、CFO、品茶师等角色，团队成员状态可以是正常、暂停、退出、待审核等状态。
// 唯一活动主体，承担发起、协作、茶会、活动、通知、讨论、任务、消息，都由团队承接。个人、家庭仅是背景上下文关系基础。
// 团队之间可以相互关注，传递消息。团队与个人/家庭之间不能相互关注，直接传递消息，个人/家庭也不能被直接关注。
type Team struct {
	Id           int
	Uuid         string
	Name         string
	Mission      string // 团队使命/目标
	FounderId    int    // 团队发起人茶友id
	Class        int    // 团队类型：0-系统团队，1-开放式，2-封闭式，3-线下茶会家庭临时监护团队，10-开放式草团，20-封闭式草团，31-已婉拒开放式，32-已婉拒封闭式
	Nature       int    // 团队性质：0-未知/特殊，1-职业，2-业余
	Abbreviation string // 队名简称
	Logo         string // $事业茶团标志
	Tags         string // 分类标签；业余团队=用户自由填写（逗号分隔），职业团队=系统按行业代码生成的展示快照
	IsPrivate    bool   // 是否私密：true-私密团队（不公开但可接收通知），false-公开团队

	// 行业分类（职业团队专用，参考《国民经济行业分类》）
	PrimaryIndustryTagID int    // 主行业标签 id（industry_tags.id）；0 表示未设置，即业余团队
	IndustryPath         string // 行业代码路径，如 "C/C13"，用于按 code 前缀上卷搜索

	CreatedAt time.Time
	UpdatedAt *time.Time
	DeletedAt *time.Time // 软删除时间戳，NULL表示未删除
}

// teamSelectColumns teams 表标准查询列，顺序与 scanTeam 一致
const teamSelectColumns = "id, uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, is_private, updated_at, deleted_at, tags, primary_industry_tag_id, industry_path"

// scanTeam 按 teamSelectColumns 的顺序扫描一行 teams 记录
func scanTeam(scanner interface{ Scan(dest ...any) error }) (Team, error) {
	var team Team
	err := scanner.Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId,
		&team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo,
		&team.IsPrivate, &team.UpdatedAt, &team.DeletedAt, &team.Tags,
		&team.PrimaryIndustryTagID, &team.IndustryPath)
	return team, err
}

// 某个team加入某个group记录
// 注意：一个team只能加入一个group一次，已加入的team不能再加入其他group
type TeamGroupMembership struct {
	Id        int
	Uuid      string
	GroupId   int
	TeamId    int // 团队id,唯一约束，用于限制一个团队只能加入一个集团一次
	CreatedAt time.Time
}

// TeamGroupMembership.Create() 创建团队加入集团的记录
func (membership *TeamGroupMembership) Create() (err error) {
	statement := "INSERT INTO team_group_memberships (uuid, group_id, team_id, created_at) VALUES ($1, $2, $3, $4) RETURNING id"
	err = DB.QueryRow(statement, membership.Uuid, membership.GroupId, membership.TeamId, membership.CreatedAt).Scan(&membership.Id)
	return err
}

// TeamGroupMembership.GetByTeamId() 根据team_id获取团队加入集团的记录
func GetTeamGroupMembershipByTeamId(teamId int) (membership TeamGroupMembership, err error) {
	statement := "SELECT id, uuid, group_id, team_id, created_at FROM team_group_memberships WHERE team_id = $1"
	err = DB.QueryRow(statement, teamId).Scan(&membership.Id, &membership.Uuid, &membership.GroupId, &membership.TeamId, &membership.CreatedAt)
	return
}

// 判断team是否曾经加入过group，返回true，否则返回false
// 存在记录即可判定曾经加入过
func HasEverJoinedGroup(teamId int) (bool, error) {
	statement := "SELECT COUNT(*) FROM team_group_memberships WHERE team_id = $1"
	var count int
	err := DB.QueryRow(statement, teamId).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

// TeamMemberStatus 团队成员状态类型
type TeamMemberStatus int

const (
	TeamMemberStatusBlacklist TeamMemberStatus = 0 // 黑名单（禁止参与）
	TeamMemberStatusActive    TeamMemberStatus = 1 // 正常（活跃成员）
	TeamMemberStatusSuspended TeamMemberStatus = 2 // 暂停（临时限制）
	TeamMemberStatusResigned  TeamMemberStatus = 3 // 已退出（主动离开）
	TeamMemberStatusPending   TeamMemberStatus = 4 // 待审核（申请中）
)

// TeamMember 团队成员=当前$事业茶团加入成员记录
type TeamMember struct {
	Id        int
	Uuid      string
	TeamId    int
	UserId    int
	Role      int              // 角色，职务：0-未知，1-CEO，2-CTO，3-CMO，4-CFO，5-品茶师
	Status    TeamMemberStatus // 成员状态
	CreatedAt time.Time
	UpdatedAt *time.Time
	DeletedAt *time.Time // 软删除时间戳，NULL表示未删除
}

// GetRoleName 返回角色名称
func (member *TeamMember) GetRoleName() string {
	return RoleNameMap[member.Role]
}

// IsCoreMember 检查是否为核心成员（CEO/CTO/CMO/CFO）
func (member *TeamMember) IsCoreMember() bool {
	return member.Role >= RoleCEO && member.Role <= RoleCFO
}

// IsCEO 检查是否为 CEO
func (member *TeamMember) IsCEO() bool {
	return member.Role == RoleCEO
}

// GetStatus 返回团队成员状态的中文描述
func (member *TeamMember) GetStatus() string {
	switch member.Status {
	case TeamMemberStatusBlacklist:
		return "黑名单"
	case TeamMemberStatusActive:
		return "正常品茶"
	case TeamMemberStatusSuspended:
		return "暂停品茶"
	case TeamMemberStatusResigned:
		return "退出茶团"
	case TeamMemberStatusPending:
		return "待审核"
	default:
		return "未知"
	}
}

// IsDeleted 检查团队是否已被软删除
func (team *Team) IsDeleted() bool {
	return team.DeletedAt != nil
}

func (team *Team) IsOpen() bool {
	return team.Class == TeamClassOpen || team.Class == TeamClassOpenDraft
}

// IsProfessional 判断是否为职业团队
func (team *Team) IsProfessional() bool {
	return team.Nature == TeamNatureProfessional
}

// IsAmateur 判断是否为业余团队
func (team *Team) IsAmateur() bool {
	return team.Nature == TeamNatureAmateur
}

// IsNatureUnknown 判断团队性质是否未分类（系统团队默认）
func (team *Team) IsNatureUnknown() bool {
	return team.Nature == TeamNatureUnknown
}

// NatureName 返回团队性质的中文描述
func (team *Team) NatureName() string {
	switch team.Nature {
	case TeamNatureUnknown:
		return "系统/特殊"
	case TeamNatureProfessional:
		return "职业团队"
	case TeamNatureAmateur:
		return "业余团队"
	default:
		return "未知"
	}
}

// IsPeerCandidate 判断该团队是否能参与同行判断（职业团队才参与）
// 注意：系统团队（class = 0）和自由者团队（nature = 0）不参与同行判断
func (team *Team) IsPeerCandidate() bool {
	return team.IsProfessional() &&
		!team.IsDeleted() &&
		team.IsActive() &&
		team.Class != TeamClassSpaceship
}

// SoftDelete 软删除团队
func (team *Team) SoftDelete() error {
	now := time.Now()
	team.DeletedAt = &now
	statement := "UPDATE teams SET deleted_at = $1, updated_at = $2 WHERE id = $3"
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return err
	}
	defer stmt.Close()
	_, err = stmt.Exec(now, now, team.Id)
	return err
}

// Restore 恢复已软删除的团队
func (team *Team) Restore() error {
	team.DeletedAt = nil
	now := time.Now()
	statement := "UPDATE teams SET deleted_at = NULL, updated_at = $1 WHERE id = $2"
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return err
	}
	defer stmt.Close()
	_, err = stmt.Exec(now, team.Id)
	return err
}

// IsActive 检查团队是否处于活跃状态（未删除且为正式团队）
func (team *Team) IsActive() bool {
	return !team.IsDeleted() && (team.Class == TeamClassOpen || team.Class == TeamClassClose)
}

// 成员"退出$事业茶团声明书"（相当于辞职信？）
type TeamMemberResignation struct {
	Id               int
	Uuid             string
	TeamId           int //"声明退出$事业茶团"所指向的$事业茶团id
	CeoUserId        int //时任$事业茶团CEO茶友id，
	CoreMemberUserId int //时任核心成员茶友id，要求双确认，如果有核心成员，也要同意退出

	MemberId          int //声明退出$事业茶团的成员id(team_member.id)
	MemberUserId      int //声明退出$事业茶团的茶友id
	MemberCurrentRole int //时任角色

	Title     string //标题
	Content   string //内容
	Status    int    //声明状态： 0、未读，1、已读，2、已核对，3、已批准，4、挽留中(未批准)，5、强行退出
	CreatedAt time.Time
	UpdatedAt *time.Time
}

const (
	ResignationStatusUnread          = iota // 0 未阅读
	ResignationStatusRead                   // 1 已阅读
	ResignationStatusCoreMemberAgree        // 2 核心成员同意
	ResignationStatusApproved               // 3 CEO批准
	ResignationStatusPending                // 4 挽留中
	ResignationStatusForced                 // 5 强行退出
)

// TeamMemberResignation.GetStatus()
func (resignation *TeamMemberResignation) GetStatus() string {
	switch resignation.Status {
	case 0:
		return "未阅读"
	case 1:
		return "已阅读"
	case 2:
		return "核心成员同意"
	case 3:
		return "CEO批准"
	case 4:
		return "挽留中"
	case 5:
		return "强行退出"
	}
	return ""
}

// TeamMemberResignation.Create()
func (resignation *TeamMemberResignation) Create() (err error) {
	statement := "INSERT INTO team_member_resignations (uuid, team_id, ceo_user_id, core_member_user_id, member_id, member_user_id, member_current_role, title, content, status, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id, uuid"
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	err = stmt.QueryRow(Random_UUID(), resignation.TeamId, resignation.CeoUserId, resignation.CoreMemberUserId, resignation.MemberId, resignation.MemberUserId, resignation.MemberCurrentRole, resignation.Title, resignation.Content, resignation.Status, time.Now()).Scan(&resignation.Id, &resignation.Uuid)
	return
}

// TeamMemberResignation.CreatedAtDate()
func (resignation *TeamMemberResignation) CreatedAtDate() string {
	return resignation.CreatedAt.Format("2006-01-02")
}

// TeamMemberResignation.Get()
func (resignation *TeamMemberResignation) Get() (err error) {
	statement := "SELECT id, uuid, team_id, ceo_user_id, core_member_user_id, member_id, member_user_id, member_current_role, title, content, status, created_at, updated_at FROM team_member_resignations WHERE id = $1"
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	err = stmt.QueryRow(resignation.Id).Scan(&resignation.Id, &resignation.Uuid, &resignation.TeamId, &resignation.CeoUserId, &resignation.CoreMemberUserId, &resignation.MemberId, &resignation.MemberUserId, &resignation.MemberCurrentRole, &resignation.Title, &resignation.Content, &resignation.Status, &resignation.CreatedAt, &resignation.UpdatedAt)
	return
}

// TeamMemberResignation.GetByUuid()
func (resignation *TeamMemberResignation) GetByUuid() (err error) {
	statement := "SELECT id, uuid, team_id, ceo_user_id, core_member_user_id, member_id, member_user_id, member_current_role, title, content, status, created_at, updated_at FROM team_member_resignations WHERE uuid = $1"
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	err = stmt.QueryRow(resignation.Uuid).Scan(&resignation.Id, &resignation.Uuid, &resignation.TeamId, &resignation.CeoUserId, &resignation.CoreMemberUserId, &resignation.MemberId, &resignation.MemberUserId, &resignation.MemberCurrentRole, &resignation.Title, &resignation.Content, &resignation.Status, &resignation.CreatedAt, &resignation.UpdatedAt)
	return
}

// TeamMemberResignation.UpdateCeoUserIdCoreMemberUserIdStatus()
func (resignation *TeamMemberResignation) UpdateCeoUserIdCoreMemberUserIdStatus() (err error) {
	statement := "UPDATE team_member_resignations SET ceo_user_id = $1, core_member_user_id = $2, status = $3, updated_at = $4 WHERE id = $5"
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	_, err = stmt.Exec(resignation.CeoUserId, resignation.CoreMemberUserId, resignation.Status, resignation.UpdatedAt, resignation.Id)
	return
}

// TeamMemberResignations.GetByUserIdAndTeamId()  获取某个用户在某个$事业茶团的全部"退出$事业茶团声明书"
func GetResignationsByUserIdAndTeamId(user_id, team_id int) (resignations []TeamMemberResignation, err error) {
	rows, err := DB.Query("SELECT id, uuid, team_id, ceo_user_id, core_member_user_id, member_id, member_user_id, member_current_role, title, content, status, created_at, updated_at FROM team_member_resignations WHERE member_user_id = $1 AND team_id = $2", user_id, team_id)
	if err != nil {
		return
	}
	for rows.Next() {
		resignation := TeamMemberResignation{}
		if err = rows.Scan(&resignation.Id, &resignation.Uuid, &resignation.TeamId, &resignation.CeoUserId, &resignation.CoreMemberUserId, &resignation.MemberId, &resignation.MemberUserId, &resignation.MemberCurrentRole, &resignation.Title, &resignation.Content, &resignation.Status, &resignation.CreatedAt, &resignation.UpdatedAt); err != nil {
			return
		}
		resignations = append(resignations, resignation)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return
}

// TeamMemberResignations.GetByTeamId() 获取某个$事业茶团的全部"退出$事业茶团声明书"
func GetResignationsByTeamId(team_id int) (resignations []TeamMemberResignation, err error) {
	rows, err := DB.Query("SELECT id, uuid, team_id, ceo_user_id, core_member_user_id, member_id, member_user_id, member_current_role, title, content, status, created_at, updated_at FROM team_member_resignations WHERE team_id = $1 ORDER BY created_at DESC", team_id)
	if err != nil {
		return
	}
	for rows.Next() {
		resignation := TeamMemberResignation{}
		if err = rows.Scan(&resignation.Id, &resignation.Uuid, &resignation.TeamId, &resignation.CeoUserId, &resignation.CoreMemberUserId, &resignation.MemberId, &resignation.MemberUserId, &resignation.MemberCurrentRole, &resignation.Title, &resignation.Content, &resignation.Status, &resignation.CreatedAt, &resignation.UpdatedAt); err != nil {
			return
		}
		resignations = append(resignations, resignation)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return
}

// GetResignationsByUserId() 获取某个用户的全部"退出$事业茶团声明书"
func GetResignationsByUserId(user_id int) (resignations []TeamMemberResignation, err error) {
	rows, err := DB.Query("SELECT id, uuid, team_id, ceo_user_id, core_member_user_id, member_id, member_user_id, member_current_role, title, content, status, created_at, updated_at FROM team_member_resignations WHERE member_user_id = $1 ORDER BY created_at DESC", user_id)
	if err != nil {
		return
	}
	for rows.Next() {
		resignation := TeamMemberResignation{}
		if err = rows.Scan(&resignation.Id, &resignation.Uuid, &resignation.TeamId, &resignation.CeoUserId, &resignation.CoreMemberUserId, &resignation.MemberId, &resignation.MemberUserId, &resignation.MemberCurrentRole, &resignation.Title, &resignation.Content, &resignation.Status, &resignation.CreatedAt, &resignation.UpdatedAt); err != nil {
			return
		}
		resignations = append(resignations, resignation)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return
}

// 用户的"默认$事业茶团"设置记录
type UserDefaultTeam struct {
	Id        int
	Uuid      string
	UserId    int
	TeamId    int
	CreatedAt time.Time
}

// $事业茶团成员角色变动声明
type TeamMemberRoleNotice struct {
	Id                int
	Uuid              string
	TeamId            int    //声明$事业茶团
	CeoId             int    //时任$事业茶团CEO茶友id
	MemberId          int    //成员id(team_member.id)
	MemberCurrentRole int    //当前角色
	NewRole           int    //新角色
	Title             string //标题
	Content           string //内容
	Status            int    //声明状态 0:未读,1:已读,2:已处理
	CreatedAt         time.Time
	UpdatedAt         *time.Time
}

// TeamMemberRoleNotice.CreatedAtDate()
func (notice *TeamMemberRoleNotice) CreatedAtDate() string {
	return notice.CreatedAt.Format("2006-01-02")
}

// TeamMemberRoleNotice.Create()
func (notice *TeamMemberRoleNotice) Create() (err error) {
	statement := "INSERT INTO team_member_role_notices (uuid, team_id, ceo_id, member_id, member_current_role, new_role, title, content, status, created_at) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING id, uuid"
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	err = stmt.QueryRow(Random_UUID(), notice.TeamId, notice.CeoId, notice.MemberId, notice.MemberCurrentRole, notice.NewRole, notice.Title, notice.Content, notice.Status, time.Now()).Scan(&notice.Id, &notice.Uuid)
	return
}

// TeamMemberRoleNotice.Get()
func (notice *TeamMemberRoleNotice) Get() (err error) {
	statement := "SELECT id, uuid, team_id, ceo_id, member_id, member_current_role, new_role, title, content, status, created_at, updated_at FROM team_member_role_notices WHERE id = $1"
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	err = stmt.QueryRow(notice.Id).Scan(&notice.Id, &notice.Uuid, &notice.TeamId, &notice.CeoId, &notice.MemberId, &notice.MemberCurrentRole, &notice.NewRole, &notice.Title, &notice.Content, &notice.Status, &notice.CreatedAt, &notice.UpdatedAt)
	return
}

// TeamMemberRoleNotice.GetByTeamId()
func GetMemberRoleNoticesByTeamId(team_id int) (notices []TeamMemberRoleNotice, err error) {
	rows, err := DB.Query("SELECT id, uuid, team_id, ceo_id, member_id, member_current_role, new_role, title, content, status, created_at, updated_at FROM team_member_role_notices WHERE team_id = $1", team_id)
	if err != nil {
		return
	}
	for rows.Next() {
		notice := TeamMemberRoleNotice{}
		if err = rows.Scan(&notice.Id, &notice.Uuid, &notice.TeamId, &notice.CeoId, &notice.MemberId, &notice.MemberCurrentRole, &notice.NewRole, &notice.Title, &notice.Content, &notice.Status, &notice.CreatedAt, &notice.UpdatedAt); err != nil {
			return
		}
		notices = append(notices, notice)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return
}

// Team.CountTeamMemberRoleNotices() 统计某个$事业茶团的角色调整声明数量
func (team *Team) CountTeamMemberRoleNotices() (count int, err error) {
	statement := "SELECT COUNT(*) FROM team_member_role_notices WHERE team_id = $1"
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	err = stmt.QueryRow(team.Id).Scan(&count)
	return
}

// TeamMemberRoleNotice.UpdateStatus()
func (notice *TeamMemberRoleNotice) UpdateStatus() (err error) {
	statement := "UPDATE team_member_role_notices SET status = $1 WHERE id = $2"
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	_, err = stmt.Exec(notice.Status, notice.Id)
	return
}

// TeamMemberRoleNotice.Update()
func (notice *TeamMemberRoleNotice) Update() (err error) {
	statement := "UPDATE team_member_role_notices SET team_id = $1, ceo_id = $2, member_id = $3, member_current_role = $4, new_role = $5, title = $6, content = $7, status = $8, updated_at = $9 WHERE id = $10"
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	_, err = stmt.Exec(notice.TeamId, notice.CeoId, notice.MemberId, notice.MemberCurrentRole, notice.NewRole, notice.Title, notice.Content, notice.Status, time.Now(), notice.Id)
	return
}

var TeamProperty = map[int]string{
	0:  "星际茶棚$",
	1:  "开放式$",
	2:  "封闭式$",
	10: "开放式草团",
	20: "封闭式草团",
	31: "已接纳开团",
	32: "已婉拒闭团",
}

// 根据给出的团队简称关键词（keyword），查询相似的team.Abbreviation，返回 []team,err，限制返回结果数量为limit
func SearchTeamByAbbreviation(keyword string, limit int, ctx context.Context) ([]Team, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	teams := []Team{}
	rows, err := DB.QueryContext(ctx, "SELECT id, uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, is_private, updated_at, deleted_at, tags, primary_industry_tag_id, industry_path FROM teams WHERE abbreviation LIKE $1 AND deleted_at IS NULL AND is_private = false LIMIT $2", "%"+keyword+"%", limit)
	if err != nil {
		return teams, err
	}
	for rows.Next() {
		team := Team{}
		if err = rows.Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.DeletedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath); err != nil {
			return teams, err
		}
		teams = append(teams, team)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return teams, nil
}

// Create() UserDefaultTeam{}创建用户设置默认$事业茶团的记录
func (udteam *UserDefaultTeam) Create() (err error) {
	statement := "INSERT INTO user_default_teams (user_id, team_id, created_at) VALUES ($1, $2, $3) RETURNING id"
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	err = stmt.QueryRow(udteam.UserId, udteam.TeamId, time.Now()).Scan(&udteam.Id)
	return
}

// GetLastDefaultTeam() 根据user.Id从user_default_teams表和teams表，获取用户最后记录的1个team
func (user *User) GetLastDefaultTeam() (team Team, err error) {
	team = Team{}
	err = DB.QueryRow("SELECT teams.id, teams.uuid, teams.name, teams.mission, teams.founder_id, teams.created_at, teams.class, teams.nature, teams.abbreviation, teams.logo, teams.is_private, teams.updated_at, teams.tags, teams.primary_industry_tag_id, teams.industry_path FROM teams JOIN user_default_teams ON teams.id = user_default_teams.team_id WHERE user_default_teams.user_id = $1 AND teams.deleted_at IS NULL ORDER BY user_default_teams.created_at DESC", user.Id).Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath)
	return
}

// GetTeamMemberRoleByTeamId() 获取用户在给定$事业茶团中担任的角色
func GetTeamMemberRoleByTeamIdAndUserId(team_id, user_id int) (role int, err error) {
	err = DB.QueryRow("SELECT role FROM team_members WHERE team_id = $1 AND user_id = $2", team_id, user_id).Scan(&role)
	return
}

// SurvivalTeams() 获取用户当前所在的状态正常的全部$事业茶团
// team.class = 0、1 or 2（团队类型：0-系统团队，1-开放式，2-封闭式，3-线下茶会家庭临时监护团队）, team_members.status = 1（成员状态：1-正常（活跃成员））
func GetUserSurvivalTeams(user_id int, ctx context.Context) ([]Team, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	query := `
        SELECT teams.id, teams.uuid, teams.name, teams.mission, teams.founder_id, teams.created_at, teams.class, teams.nature, teams.abbreviation, teams.logo, teams.is_private, teams.updated_at, teams.tags, teams.primary_industry_tag_id, teams.industry_path
        FROM teams
        JOIN team_members ON teams.id = team_members.team_id
        WHERE team_members.user_id = $1 AND team_members.status = $2 AND teams.deleted_at IS NULL`

	estimatedCapacity := util.Config.MaxSurvivalTeams //设定用户最大允许活跃$事业茶团数值
	teams := make([]Team, 0, estimatedCapacity)

	query += ` LIMIT $3` // 限制最大团队数
	rows, err := DB.QueryContext(ctx, query, user_id, TeamMemberStatusActive, estimatedCapacity)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		team := Team{}
		if err = rows.Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath); err != nil {
			return nil, err
		}
		teams = append(teams, team)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err = rows.Err(); err != nil {
		return nil, err
	}

	return teams, nil
}

// SurvivalTeamsCount() 获取用户当前所在的状态正常的全部$事业茶团计数(包括系统预留的"自由者"$事业茶团)
func GetUserSurvivalTeamsCount(user_id int) (count int, err error) {
	query := `
        SELECT COUNT(DISTINCT teams.id)
        FROM teams
        JOIN team_members ON teams.id = team_members.team_id
        WHERE team_members.user_id = $1 AND team_members.status = $2 AND teams.deleted_at IS NULL`

	err = DB.QueryRow(query, user_id, TeamMemberStatusActive).Scan(&count)

	return
}

// 获取用户全部$事业团队id，排除无事业意义自由者团队id
// 包含曾经已经退出的团队id，
// 包含已经被删除的团队id，
func GetUserAllTeamsId(user_id int) (team_ids []int, err error) {
	query := `
		SELECT teams.id
		FROM teams
		JOIN team_members ON teams.id = team_members.team_id
		WHERE team_members.user_id = $1 AND team.id != $2`
	err = DB.QueryRow(query, user_id, TeamIdFreelancer).Scan(&team_ids)
	return
}

// 获取全部用户职业团队id
// 包括已经退出的团队id，
// 包括已经被删除的团队id，
func GetUserAllProfessionalTeamsId(user_id int) (team_ids []int, err error) {
	query := `
		SELECT teams.id
		FROM teams
		JOIN team_members ON teams.id = team_members.team_id
		WHERE team_members.user_id = $1 AND teams.nature = $2`
	rows, err := DB.Query(query, user_id, TeamNatureProfessional)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var teamId int
		if err := rows.Scan(&teamId); err != nil {
			return nil, err
		}
		team_ids = append(team_ids, teamId)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return team_ids, nil
}

// 获取用户创建的全部$事业茶团，FounderId = UserId
// AWS CodeWhisperer assist in writing
func (user *User) HoldTeams() (teams []Team, err error) {
	rows, err := DB.Query("SELECT id, uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, is_private, updated_at, tags, primary_industry_tag_id, industry_path FROM teams WHERE founder_id = $1 AND deleted_at IS NULL", user.Id)
	if err != nil {
		return
	}
	for rows.Next() {
		team := Team{}
		if err = rows.Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath); err != nil {
			return
		}
		teams = append(teams, team)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return
}

// 用户担任CEO的$事业茶团，team_member.role = 1
// AWS CodeWhisperer assist in writing
func (user *User) CeoTeams() (teams []Team, err error) {
	rows, err := DB.Query("SELECT teams.id, teams.uuid, teams.name, teams.mission, teams.founder_id, teams.created_at, teams.class, teams.nature, teams.abbreviation, teams.logo, teams.is_private, teams.updated_at, teams.tags, teams.primary_industry_tag_id, teams.industry_path FROM teams, team_members WHERE team_members.user_id = $1 AND team_members.team_id = teams.id AND team_members.role = $2 AND teams.deleted_at IS NULL", user.Id, RoleCEO)
	if err != nil {
		return
	}
	for rows.Next() {
		team := Team{}
		if err = rows.Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath); err != nil {
			return
		}
		teams = append(teams, team)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return
}

// user.FounderTeams() 用户创建的全部$事业茶团，team.FounderId = user.Id, return teams []team
func (usre *User) FounderTeams() (teams []Team, err error) {
	rows, err := DB.Query("SELECT teams.id, teams.uuid, teams.name, teams.mission, teams.founder_id, teams.created_at, teams.class, teams.nature, teams.abbreviation, teams.logo, teams.is_private, teams.updated_at, teams.tags, teams.primary_industry_tag_id, teams.industry_path FROM teams WHERE teams.founder_id = $1 AND teams.deleted_at IS NULL", usre.Id)
	if err != nil {
		return
	}
	for rows.Next() {
		team := Team{}
		if err = rows.Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath); err != nil {
			return
		}
		teams = append(teams, team)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return

}

// 用户担任核心高管成员的全部$事业茶团，team_member.role in (1,2,3,4)
// AWS CodeWhisperer assist in writing
func (user *User) CoreExecTeams() (teams []Team, err error) {
	rows, err := DB.Query("SELECT teams.id, teams.uuid, teams.name, teams.mission, teams.founder_id, teams.created_at, teams.class, teams.nature, teams.abbreviation, teams.logo, teams.is_private, teams.updated_at, teams.tags, teams.primary_industry_tag_id, teams.industry_path FROM teams, team_members WHERE team_members.user_id = $1 AND team_members.team_id = teams.id AND team_members.role IN ($2, $3, $4, $5) AND teams.deleted_at IS NULL", user.Id, RoleCEO, RoleCTO, RoleCMO, RoleCFO)
	if err != nil {
		return
	}
	for rows.Next() {
		team := Team{}
		if err = rows.Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath); err != nil {
			return
		}
		teams = append(teams, team)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return
}

// 用户作为普通成员的全部$事业茶团，team_member.role = 5
// AWS CodeWhisperer assist in writing
func (user *User) NormalExecTeams() (teams []Team, err error) {
	rows, err := DB.Query("SELECT teams.id, teams.uuid, teams.name, teams.mission, teams.founder_id, teams.created_at, teams.class, teams.nature, teams.abbreviation, teams.logo, teams.is_private, teams.updated_at, teams.tags, teams.primary_industry_tag_id, teams.industry_path FROM teams, team_members WHERE team_members.user_id = $1 AND team_members.team_id = teams.id AND team_members.role = $2 AND teams.deleted_at IS NULL", user.Id, RoleTaster)
	if err != nil {
		return
	}
	for rows.Next() {
		team := Team{}
		if err = rows.Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath); err != nil {
			return
		}
		teams = append(teams, team)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return
}

// format the created time to display nicely on the screen
func (team *Team) CreatedAtDate() string {
	return team.CreatedAt.Format(FMT_DATE_CN)
}

// Team.Create()创建$事业茶团
func (team *Team) Create() (err error) {
	statement := "INSERT INTO teams (uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, is_private, tags) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) RETURNING id, uuid"
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	err = stmt.QueryRow(Random_UUID(), team.Name, team.Mission, team.FounderId, time.Now(), team.Class, team.Nature, team.Abbreviation, team.Logo, team.IsPrivate, team.Tags).Scan(&team.Id, &team.Uuid)
	return
}

// 根据邀请函中的TeamId，查询一个$事业茶团
// AWS CodeWhisperer assist in writing
func (invitation *Invitation) Team() (team Team, err error) {
	team = Team{}
	err = DB.QueryRow("SELECT id, uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, is_private, updated_at, tags, primary_industry_tag_id, industry_path FROM teams WHERE id = $1 AND deleted_at IS NULL", invitation.TeamId).
		Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath)
	return
}

// get the nember of teams
// AWS CodeWhisperer assist in writing
// 统计全部注册$事业茶团数量
func GetNumAllTeams() (count int) {
	rows, _ := DB.Query("SELECT COUNT(*) FROM teams WHERE deleted_at IS NULL")
	for rows.Next() {
		if err := rows.Scan(&count); err != nil {
			return
		}
	}
	if err := rows.Err(); err != nil {
		return 0
	}
	rows.Close()
	return
}

// 统计某个$事业茶团的成员数
// AWS CodeWhisperer assist in writing
func (team *Team) NumMembers() (count int, err error) {
	rows, _ := DB.Query("SELECT COUNT(*) FROM team_members WHERE team_id = $1 AND status < $2", team.Id, TeamMemberStatusResigned)
	for rows.Next() {
		if err := rows.Scan(&count); err != nil {
			return 0, err
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	rows.Close()
	return
}

// 统计某个$事业茶团活跃状态成员数，不包括已经退出的成员
func (team *Team) NumActiveMembers() (count int, err error) {
	rows, _ := DB.Query("SELECT COUNT(*) FROM team_members WHERE team_id = $1 AND status = $2", team.Id, TeamMemberStatusActive)
	for rows.Next() {
		if err := rows.Scan(&count); err != nil {
			return 0, err
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	rows.Close()
	return
}

// user.CountTeamsByFounderId() 获取用户创建的$事业茶团数量值
func (user *User) CountTeamsByFounderId() (count int, err error) {
	rows, err := DB.Query("SELECT COUNT(*) FROM teams WHERE founder_id = $1 AND deleted_at IS NULL", user.Id)
	if err != nil {
		return 0, err
	}
	for rows.Next() {
		if err = rows.Scan(&count); err != nil {
			return
		}
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	rows.Close()
	return
}

// GetTeamByID 根据UUID或ID获取一个$事业茶团详情
func GetTeamByID(uuid string) (team Team, err error) {
	if uuid == "" {
		return team, fmt.Errorf("uuid is empty")
	}
	// 先以uuid查询，如果不存在，再以id查询
	team = Team{}
	err = DB.QueryRow("SELECT id, uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, is_private, updated_at, tags, primary_industry_tag_id, industry_path FROM teams WHERE uuid = $1 AND deleted_at IS NULL", uuid).
		Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath)
	if err != nil {
		if err == sql.ErrNoRows {
			err = DB.QueryRow("SELECT id, uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, is_private, updated_at, tags, primary_industry_tag_id, industry_path FROM teams WHERE id = $1 AND deleted_at IS NULL", uuid).
				Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath)
		} else {
			return team, fmt.Errorf("查询团队失败:参数: %s, %v", uuid, err)
		}
	}
	return
}

// 根据用户提交的当前Uuid获取一个$事业茶团详情
func GetTeamByUUID(uuid string) (team Team, err error) {

	team = Team{}
	err = DB.QueryRow("SELECT id, uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, is_private, updated_at, tags, primary_industry_tag_id, industry_path FROM teams WHERE uuid = $1 AND deleted_at IS NULL", uuid).
		Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath)
	return
}

// Team.Get() 根据$事业茶团Id获取$事业茶团
func (team *Team) Get() (err error) {
	if team.Id == TeamIdNone {
		return fmt.Errorf("team not found with id: %d", team.Id)
	}
	err = DB.QueryRow("SELECT id, uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, is_private, updated_at, tags, primary_industry_tag_id, industry_path FROM teams WHERE id = $1 AND deleted_at IS NULL", team.Id).
		Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath)
	return
}

// 获取$事业茶团，查询普通成员，role=5,status = TeMemberStatusActive的方法
func (team *Team) NormalMembers() (team_members []TeamMember, err error) {

	if team.Id == TeamIdNone {
		return nil, fmt.Errorf("team not found with id: %d", team.Id)
	}
	if team.Id == TeamIdFreelancer {
		return nil, fmt.Errorf("team member cannot find with id: %d", team.Id)
	}
	rows, err := DB.Query("SELECT id, uuid, team_id, user_id, role, created_at, status, updated_at FROM team_members WHERE team_id = $1 AND role = $2 AND status = $3", team.Id, RoleTaster, TeamMemberStatusActive)
	if err != nil {
		return
	}
	for rows.Next() {
		teamMember := TeamMember{}
		if err = rows.Scan(&teamMember.Id, &teamMember.Uuid, &teamMember.TeamId, &teamMember.UserId, &teamMember.Role, &teamMember.CreatedAt, &teamMember.Status, &teamMember.UpdatedAt); err != nil {
			return
		}
		team_members = append(team_members, teamMember)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return
}

// coreMember() 返回$事业茶团核心成员,teamMember.Role in (1,2,3,4),status = TeMemberStatusActive
// 排序：CEO > CTO > CMO > CFO
func (team *Team) CoreMembers() (team_members []TeamMember, err error) {
	if team.Id == TeamIdNone {
		return nil, fmt.Errorf("team not found with id: %d", team.Id)
	}
	if team.Id == TeamIdFreelancer {
		return nil, fmt.Errorf("team member cannot find with id: %d", team.Id)
	}
	rows, err := DB.Query(`
		SELECT id, uuid, team_id, user_id, role, created_at, status, updated_at
		FROM team_members
		WHERE team_id = $1 AND role IN ($2, $3, $4, $5) AND status = $6
		ORDER BY role ASC`, team.Id, RoleCEO, RoleCTO, RoleCMO, RoleCFO, TeamMemberStatusActive)
	if err != nil {
		return
	}
	for rows.Next() {
		teamMember := TeamMember{}
		if err = rows.Scan(&teamMember.Id, &teamMember.Uuid, &teamMember.TeamId, &teamMember.UserId, &teamMember.Role, &teamMember.CreatedAt, &teamMember.Status, &teamMember.UpdatedAt); err != nil {
			return
		}
		team_members = append(team_members, teamMember)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return
}

// GetActiveMemberUserIdsByTeamId() 从TeamMember获取某个茶团，全部状态正常的成员User_ids，返回 []user_id, err
// 因为$事业茶团成员中可能存在多种状态的成员，所以查询条件中需要加上status = 1（正常状态）
func GetActiveMemberUserIdsByTeamId(team_id int) (user_ids []int, err error) {
	if team_id == TeamIdNone {
		return nil, fmt.Errorf("team not found with id: %d", team_id)
	}
	if team_id == TeamIdFreelancer {
		return nil, fmt.Errorf("team member cannot find with id: %d", team_id)
	}
	rows, err := DB.Query("SELECT user_id FROM team_members WHERE team_id = $1 AND status = $2", team_id, TeamMemberStatusActive)
	if err != nil {
		return
	}
	for rows.Next() {
		var user_id int
		if err = rows.Scan(&user_id); err != nil {
			return
		}
		user_ids = append(user_ids, user_id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return
}

// 根据用户id，检查当前用户是否$事业茶团成员；team中是否存在某个teamMember
// 包含所有状态成员，因为$事业茶团成员中可能存在多种状态的成员，所以查询条件中不加上status条件，查询全部成员记录，再根据返回结果判断成员状态
// 如果是返回teamMember，否则返回错误
func GetMemberByTeamIdUserId(team_id, user_id int) (team_member TeamMember, err error) {
	team_member = TeamMember{}
	if team_id == TeamIdNone {
		return team_member, fmt.Errorf("team not found with id: %d", team_id)
	}
	if team_id == TeamIdFreelancer {
		return team_member, fmt.Errorf("team member cannot find with id: %d", team_id)
	}
	err = DB.QueryRow("SELECT id, uuid, team_id, user_id, role, created_at, status, updated_at FROM team_members WHERE team_id = $1 AND user_id = $2", team_id, user_id).
		Scan(&team_member.Id, &team_member.Uuid, &team_member.TeamId, &team_member.UserId, &team_member.Role, &team_member.CreatedAt, &team_member.Status, &team_member.UpdatedAt)
	// if err != nil {
	// 	if errors.Is(err, sql.ErrNoRows) {
	// 		return team_member, fmt.Errorf("team member not found with team_id: %d and user_id: %d", team_id, user_id)
	// 	}
	// 	return team_member, err
	// }

	return
}

// GetActiveMemberByUserIdAndTeamId() 从TeamMember获取某个茶团，
// 状态正常的成员User_id，返回 teamMember, err
// 因为$事业茶团成员中可能存在多种状态的成员，所以查询条件中需要加上status = 1（正常状态），查询状态正常的成员记录，再根据返回结果判断成员状态
func GetActiveMemberByUserIdAndTeamId(user_id, team_id int) (team_member TeamMember, err error) {
	team_member = TeamMember{}
	if team_id == TeamIdNone {
		return team_member, fmt.Errorf("team not found with id: %d", team_id)
	}
	if team_id == TeamIdFreelancer {
		return team_member, fmt.Errorf("team member cannot find with id: %d", team_id)
	}
	err = DB.QueryRow("SELECT id, uuid, team_id, user_id, role, created_at, status, updated_at FROM team_members WHERE team_id = $1 AND user_id = $2 AND status = $3", team_id, user_id, TeamMemberStatusActive).
		Scan(&team_member.Id, &team_member.Uuid, &team_member.TeamId, &team_member.UserId, &team_member.Role, &team_member.CreatedAt, &team_member.Status, &team_member.UpdatedAt)
	return
}

// team *Team.IsActiveMember() 检查当前用户是否$事业茶团正常状态成员；
// team中是否存在某个teamMember,如果是返回true，否则返回false
func (team *Team) IsActiveMember(user_id int) (is_member bool, err error) {
	if team.Id == TeamIdNone {
		return false, fmt.Errorf("team not found with id: %d", team.Id)
	}
	if team.Id == TeamIdFreelancer {
		return true, nil
	}
	team_member, err := GetActiveMemberByUserIdAndTeamId(user_id, team.Id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// 没有找到团队记录,不可能是成员 --[DeepSeek said]
			return false, nil
		} else {
			return false, err
		}
	}

	return team_member.UserId > 0, nil
}

// team *Team.IsCoreMember() 检查当前用户是否$事业茶团核心成员（CEO/CTO/CMO/CFO）
// 不正常状态的成员，不是核心成员
func (team *Team) IsCoreMember(user_id int) (bool, error) {
	if team.Id == TeamIdNone {
		return false, fmt.Errorf("team not found with id: %d", team.Id)
	}
	if team.Id == TeamIdFreelancer {
		return false, nil
	}
	team_member, err := GetMemberByTeamIdUserId(team.Id, user_id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	if team_member.Status != TeamMemberStatusActive {
		return false, nil
	}
	// 检查是否为核心成员角色
	return team_member.Role == RoleCEO || team_member.Role == RoleCTO || team_member.Role == RoleCMO || team_member.Role == RoleCFO, nil
}

// 查询一个$事业茶团team的担任CEO的成员资料，不是founder，是teamMember.Role = 1，
// 因为$事业茶团创始人不一定担任CEO角色，CEO角色也不一定由创始人担任，所以需要单独查询担任CEO角色的成员资料,
// 因为$事业茶团成员中可能存在CEO角色的成员被设置为离职状态，所以查询条件中需要加上status = 1（正常状态）
// 因为$事业茶团成员中可能存在多个CEO角色的成员，所以查询条件中需要加上LIMIT 1，返回第一个满足条件的成员资料,
// 因为$事业茶团成员中可能不存在CEO角色的成员，所以查询结果可能为空，需要处理sql.ErrNoRows的情况，
// 排序：如果存在多个曾经担任CEO角色的成员，返回创建角色时间最晚的那个成员资料，
// 返回 (team_member TeamMember,err error)
func (team *Team) MemberCEO() (team_member TeamMember, err error) {
	team_member = TeamMember{}
	err = DB.QueryRow(`
		SELECT id, uuid, team_id, user_id, role, created_at, status, updated_at
		FROM team_members
		WHERE team_id = $1 AND role = $2 AND status = $3
		ORDER BY created_at DESC
		LIMIT 1`, team.Id, RoleCEO, TeamMemberStatusActive).
		Scan(&team_member.Id, &team_member.Uuid, &team_member.TeamId, &team_member.UserId, &team_member.Role, &team_member.CreatedAt, &team_member.Status, &team_member.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return TeamMember{}, nil
		}
		return TeamMember{}, err
	}
	return
}

// GetTeamMemberByRole() 根据角色查找$事业茶团正常状态的成员资料（status=1），用于检查$事业茶团拟邀请的新成员角色是否已经被占用
// 如果存在多个同角色的正常状态成员，返回创建时间最晚的那个
func (team *Team) GetTeamMemberByRole(role int) (team_member TeamMember, err error) {
	team_member = TeamMember{}
	err = DB.QueryRow(`
		SELECT id, uuid, team_id, user_id, role, created_at, status, updated_at
		FROM team_members
		WHERE team_id = $1 AND role = $2 AND status = $3
		ORDER BY created_at DESC
		LIMIT 1`, team.Id, role, TeamMemberStatusActive).
		Scan(&team_member.Id, &team_member.Uuid, &team_member.TeamId, &team_member.UserId, &team_member.Role, &team_member.CreatedAt, &team_member.Status, &team_member.UpdatedAt)
	if err != nil {
		// if errors.Is(err, sql.ErrNoRows) {
		// 	return TeamMember{}, nil
		// }
		return TeamMember{}, err
	}
	return
}

// CheckTeamMemberByRole 根据角色查找团队成员
// 参数:
//   - role: 要查询的角色ID
//
// 返回:
//   - *TeamMember: 如果找到返回成员指针，否则返回nil
//   - error: 如果查询出错返回错误，未找到不视为错误
func (team *Team) CheckTeamMemberByRole(role int) (*TeamMember, error) {
	if team == nil || team.Id == TeamIdNone || team.Id == TeamIdFreelancer {
		return nil, fmt.Errorf("invalid team id %d", team.Id)
	}

	if role < RoleUnknown || role > RoleTaster {
		return nil, errors.New("team role must be between 0 and 5")
	}

	teamMember := &TeamMember{}
	err := DB.QueryRow(
		"SELECT id, uuid, team_id, user_id, role, created_at, status, updated_at "+
			"FROM team_members WHERE team_id = $1 AND role = $2",
		team.Id, role,
	).Scan(
		&teamMember.Id, &teamMember.Uuid, &teamMember.TeamId,
		&teamMember.UserId, &teamMember.Role, &teamMember.CreatedAt,
		&teamMember.Status, &teamMember.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			// 未找到记录不算错误
			return nil, nil
		}
		return nil, fmt.Errorf("failed to query team member: %w", err)
	}

	return teamMember, nil
}

// 根据team_member struct 生成Create()方法
func (tM *TeamMember) Create() (err error) {
	statement := `INSERT INTO team_members (uuid, team_id, user_id, role, created_at, status)
	VALUES ($1, $2, $3, $4, $5, $6) RETURNING id,uuid`
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	err = stmt.QueryRow(Random_UUID(), tM.TeamId, tM.UserId, tM.Role, time.Now(), tM.Status).Scan(&tM.Id, &tM.Uuid)

	return
}
func (teamMember *TeamMember) CreatedAtDate() string {
	return teamMember.CreatedAt.Format(FMT_DATE_CN)
}

// GetTags 返回团队标签切片（用于模板与同行判断）
func (team *Team) GetTags() []string {
	return SplitTags(team.Tags)
}

// SplitTags 将逗号分隔的标签字符串拆分为切片，自动去除空白和空值
func SplitTags(tags string) []string {
	if tags == "" {
		return []string{}
	}
	parts := strings.Split(tags, ",")
	result := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			result = append(result, p)
		}
	}
	return result
}

// TeamMember.Get()
func (teamMember *TeamMember) Get() (err error) {
	err = DB.QueryRow("SELECT id, uuid, team_id, user_id, role, created_at, status, updated_at FROM team_members WHERE id = $1", teamMember.Id).
		Scan(&teamMember.Id, &teamMember.Uuid, &teamMember.TeamId, &teamMember.UserId, &teamMember.Role, &teamMember.CreatedAt, &teamMember.Status, &teamMember.UpdatedAt)
	return
}

// teamMemberUpdate() 更新$事业茶团成员的角色和状态
func (teamMember *TeamMember) UpdateRoleStatus() (err error) {
	statement := `UPDATE team_members SET role = $2, updated_at = $3, status = $4 WHERE id = $1`
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	_, err = stmt.Exec(teamMember.Id, teamMember.Role, time.Now(), teamMember.Status)
	return
}

// 更换$事业茶团CEO的方法，
// 团队不能空缺CEO角色，founder是默认第一个CEO，指定其他人担任CEO角色，founder的团队成员状态更新为“退出”，原角色不变成为历史
// 1、Update team_members记录中role=1的成员状态，
// 2、插入新的team_members记录，role=1，status=1，user_id为新CEO的user_id
func (teamMember *TeamMember) UpdateFirstCEO(founder_id, new_ceo_user_id int) (err error) {
	statement := `UPDATE team_members SET status = $1, updated_at = $2 WHERE team_id = $3 AND role = $4 AND founder_id = $5`
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	_, err = stmt.Exec(TeamMemberStatusResigned, time.Now(), teamMember.TeamId, RoleCEO, founder_id)
	if err != nil {
		return fmt.Errorf("team %d failed to update team member status: %w", teamMember.TeamId, err)
	}
	// 插入新的team_members记录，role=1，status=1，user_id为新CEO的user_id
	newTeamMember := &TeamMember{
		Uuid:      Random_UUID(),
		TeamId:    teamMember.TeamId,
		UserId:    new_ceo_user_id,
		Role:      RoleCEO,
		Status:    TeamMemberStatusActive,
		CreatedAt: time.Now(),
	}
	if err = newTeamMember.Create(); err != nil {
		return fmt.Errorf("team %d failed to create new CEO team member: %w", teamMember.TeamId, err)
	}

	return
}

// 根据teamMember.teamId获取Team()，返回成员所在team的信息
func (teamMember *TeamMember) Team() (team Team, err error) {
	team = Team{}
	err = DB.QueryRow("SELECT id, uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, is_private, updated_at, tags, primary_industry_tag_id, industry_path FROM teams WHERE id = $1 AND deleted_at IS NULL", teamMember.TeamId).
		Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath)
	return
}

// GetTeamByName()
func (team *Team) GetByName() (err error) {
	err = DB.QueryRow("SELECT id, uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, is_private, updated_at, tags, primary_industry_tag_id, industry_path FROM teams WHERE name = $1 AND deleted_at IS NULL", team.Name).
		Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath)
	return
}

// InvitedTeams()
// 根据ProjectId从LicenceTeam获取[]TeamId,然后用teamId，获取对应的Team，最后返回[]team
// 获取一个封闭式茶台的全部受邀请$事业茶团
func (project *Project) InvitedTeams() (teams []Team, err error) {
	rows, err := DB.Query("SELECT id, uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, is_private, updated_at, tags, primary_industry_tag_id, industry_path FROM teams WHERE id IN (SELECT team_id FROM project_invited_teams WHERE project_id = $1) AND deleted_at IS NULL", project.Id)
	if err != nil {
		return
	}
	for rows.Next() {
		team := Team{}
		if err = rows.Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath); err != nil {
			return
		}
		teams = append(teams, team)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return
}

// GetTeamByAbbreviation()
func (team *Team) GetByAbbreviation() (err error) {
	err = DB.QueryRow("SELECT id, uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, is_private, updated_at, tags, primary_industry_tag_id, industry_path FROM teams WHERE abbreviation = $1 AND deleted_at IS NULL", team.Abbreviation).
		Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath)
	return
}

// GetGroupFirstTeam 根据group.first_team_id获取team
func GetGroupFirstTeam(groupID int) (team Team, err error) {
	team = Team{}
	err = DB.QueryRow("SELECT id, uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, is_private, updated_at, deleted_at, tags, primary_industry_tag_id, industry_path FROM teams WHERE id = (SELECT first_team_id FROM groups WHERE id = $1)", groupID).
		Scan(&team.Id, &team.Uuid, &team.Name, &team.Mission, &team.FounderId, &team.CreatedAt, &team.Class, &team.Nature, &team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.DeletedAt, &team.Tags, &team.PrimaryIndustryTagID, &team.IndustryPath)
	return
}

// 获取开放式$事业茶团的数量
func OpenTeamCount() (count int) {
	rows, err := DB.Query("SELECT count(*) FROM teams WHERE class = 1 AND deleted_at IS NULL")
	if err != nil {
		return
	}
	for rows.Next() {
		if err = rows.Scan(&count); err != nil {
			return
		}
	}
	if err := rows.Err(); err != nil {
		return 0
	}
	rows.Close()
	return
}

// 获取封闭式$事业茶团数量
func ClosedTeamCount() (count int) {
	rows, err := DB.Query("SELECT count(*) FROM teams WHERE class = 2 AND deleted_at IS NULL")
	if err != nil {
		return
	}
	for rows.Next() {
		if err = rows.Scan(&count); err != nil {
			return
		}
	}
	if err := rows.Err(); err != nil {
		return 0
	}
	rows.Close()
	return
}

// 获取$事业茶团的属性
func (team *Team) TeamProperty() string {
	return TeamProperty[team.Class]
}

// Update 更新团队信息
func (team *Team) Update() error {
	now := time.Now()
	team.UpdatedAt = &now
	statement := `UPDATE teams SET primary_industry_tag_id = $10, industry_path = $11, name = $1, mission = $2, class = $3, nature = $4,
	              abbreviation = $5, logo = $6, tags = $7, is_private = $8, updated_at = $9 
	              WHERE id = $12`
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return err
	}
	defer stmt.Close()
	_, err = stmt.Exec(team.Name, team.Mission, team.Class, team.Nature, team.Abbreviation,
		team.Logo, team.Tags, team.IsPrivate, now, team.PrimaryIndustryTagID, team.IndustryPath, team.Id)
	return err
}

// UpdateClass 更新团队类型
func (team *Team) UpdateClass() (err error) {
	statement := `UPDATE teams SET class = $1, updated_at = $2 WHERE id = $3`
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	_, err = stmt.Exec(team.Class, time.Now(), team.Id)
	return
}

// UpdateLogo 更新团队标志
func (team *Team) UpdateLogo() (err error) {
	statement := `UPDATE teams SET logo = $1, updated_at = $2 WHERE id = $3`
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	_, err = stmt.Exec(team.Logo, time.Now(), team.Id)
	return
}

// UpdateAbbreviation 更新团队简称
func (team *Team) UpdateAbbreviation() (err error) {
	statement := `UPDATE teams SET abbreviation = $1, updated_at = $2 WHERE id = $3`
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	_, err = stmt.Exec(team.Abbreviation, time.Now(), team.Id)
	return
}

// UpdateName 更新团队名称
func (team *Team) UpdateName() (err error) {
	statement := `UPDATE teams SET name = $1, updated_at = $2 WHERE id = $3`
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	_, err = stmt.Exec(team.Name, time.Now(), team.Id)
	return
}

// UpdateMission 更新团队使命
func (team *Team) UpdateMission() (err error) {
	statement := `UPDATE teams SET mission = $1, updated_at = $2 WHERE id = $3`
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	_, err = stmt.Exec(team.Mission, time.Now(), team.Id)
	return
}

// UpdateIsPrivate 更新团队私密属性
func (team *Team) UpdateIsPrivate() (err error) {
	statement := `UPDATE teams SET is_private = $1, updated_at = $2 WHERE id = $3`
	stmt, err := DB.Prepare(statement)
	if err != nil {
		return
	}
	defer stmt.Close()
	_, err = stmt.Exec(team.IsPrivate, time.Now(), team.Id)
	return
}

// CreateWithTx 在事务中创建$事业茶团
func (team *Team) CreateWithTx(tx *sql.Tx) (err error) {
	err = tx.QueryRow("INSERT INTO teams (uuid, name, mission, founder_id, created_at, class, nature, abbreviation, logo, tags, is_private, primary_industry_tag_id, industry_path) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13) RETURNING id, uuid", Random_UUID(), team.Name, team.Mission, team.FounderId, time.Now(), team.Class, team.Nature, team.Abbreviation, team.Logo, team.Tags, team.IsPrivate, team.PrimaryIndustryTagID, team.IndustryPath).Scan(&team.Id, &team.Uuid)
	return
}

// CreateWithTx 在事务中创建团队成员
func (tM *TeamMember) CreateWithTx(tx *sql.Tx) (err error) {
	err = tx.QueryRow(`INSERT INTO team_members (uuid, team_id, user_id, role, created_at, status) VALUES ($1, $2, $3, $4, $5, $6) RETURNING id,uuid`, Random_UUID(), tM.TeamId, tM.UserId, tM.Role, time.Now(), tM.Status).Scan(&tM.Id, &tM.Uuid)
	return
}

// GetResignedMembersByTeamId 获取已离开的成员列表
func GetResignedMembersByTeamId(teamId int) ([]TeamMember, error) {
	rows, err := DB.Query("SELECT id, uuid, team_id, user_id, role, created_at, status, updated_at FROM team_members WHERE team_id = $1 AND status = $2 ORDER BY updated_at DESC", teamId, TeamMemberStatusResigned)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var members []TeamMember
	for rows.Next() {
		var member TeamMember
		if err = rows.Scan(&member.Id, &member.Uuid, &member.TeamId, &member.UserId, &member.Role, &member.CreatedAt, &member.Status, &member.UpdatedAt); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return members, rows.Err()
}

// IsVerifier 检查用户是否为见证者集团中任一活跃团队的活跃成员
// 原逻辑：检查用户是否属于 TeamId=3（见证者茶团）
// 新逻辑：检查用户是否属于 GroupId=1（见证者集团）的任意活跃团队
// 所有见证者集团成员（含 FirstTeam 和后续加入的成员团队）均具有同等见证者资格
func IsVerifier(userId int) bool {
	var count int
	query := `SELECT COUNT(*) FROM team_members tm
		INNER JOIN group_members gm ON tm.team_id = gm.team_id
		WHERE gm.group_id = $1
			AND tm.user_id = $2
			AND tm.status = $3
			AND gm.status = $4
			AND tm.deleted_at IS NULL
			AND gm.deleted_at IS NULL`
	err := DB.QueryRow(query, GroupIdVerifier, userId,
		TeamMemberStatusActive, GroupMemberStatusActive).Scan(&count)
	if err != nil {
		util.Debug(" Cannot check verifier group membership %v", err)
		return false
	}
	return count > 0
}

// ConvertFamilyToFriendTeam 以家庭成员为基础，创建家庭的亲友团（团队），
// 亲友可以加入该团队协助，但不强制要求必须加入，团队成员的核心职责是由CEO（家庭负责人）和CFO（配偶，如果存在且不是CEO本人）担任，其他家庭成员和亲友可以根据需要加入团队协助工作。
// 一个家庭只创建一个亲友团，可服务多个茶围，无需为每个茶围重复创建。
// 类型: TeamClassOfflineFamily
// 团队名称格式: "CEO名字家的亲友团"
// 团队使命格式: "由【CEO名字】发起的亲友团，协助家庭管理茶围活动事宜。"
// 团队简称格式: "familyId亲友团"（用于查重）
// 团队标签: "家庭,亲友团"
// 团队Logo: 使用家庭Logo
// 团队成员: CEO（家庭负责人）和CFO（配偶，如果存在且不是CEO本人）
//
// 注意：此函数创建的是需求方团队（Requester Team），当前实现中临时兼任监护方（Guardian Team）
// 理想情况下，监护方应由专业监护团队担任，而非需求方团队本身
// TODO: 未来应支持选择独立的专业监护团队
//
// 功能：创建团队后立即创建星茶账户（余额为0），预备金在入围时按需转入
//
// 如果该家庭已经存在亲友团，则直接返回现有团队ID，无需重复创建
// 返回亲友团的ID
func ConvertFamilyToFriendTeam(familyId int, ceoUser User) (int, error) {
	// 1. 参数验证
	if familyId == FamilyIdUnknown || ceoUser.Id == 0 {
		return 0, fmt.Errorf("invalid familyId or ceoUserId")
	}

	// 2. 检查该家庭是否已有亲友团（按 familyId + Class 查重）
	teamExist := Team{Abbreviation: fmt.Sprintf("%d亲友团", familyId)}
	err := teamExist.GetByAbbreviation()
	if err == nil && teamExist.Id != 0 {
		return teamExist.Id, nil // 亲友团已存在，直接返回ID
	} else if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("failed to check existing team: %v", err)
	}

	// 3. 读取家庭信息
	family, err := GetFamily(familyId)
	if err != nil {
		return 0, fmt.Errorf("failed to get family info: %v", err)
	}

	// 4. 准备亲友团信息
	team := &Team{
		Name:         fmt.Sprintf("%s家的亲友团", ceoUser.Name),
		Mission:      fmt.Sprintf("由【%s】发起的亲友团，协助家庭管理茶围活动事宜。", ceoUser.Name),
		FounderId:    ceoUser.Id,
		Class:        TeamClassOfflineFamily,
		Nature:       TeamNatureAmateur,
		Abbreviation: fmt.Sprintf("%d亲友团", familyId),
		Logo:         "teamLogo",
		IsPrivate:    false,
		Tags:         "家庭,亲友团",
	}

	// 5. 开始事务
	tx, err := DB.Begin()
	if err != nil {
		return 0, fmt.Errorf("failed to begin transaction: %v", err)
	}

	// 使用局部变量跟踪事务错误
	var txErr error
	defer func() {
		if txErr != nil {
			tx.Rollback()
		} else {
			txErr = tx.Commit()
		}
	}()

	// 6. 创建团队记录
	if txErr = team.CreateWithTx(tx); txErr != nil {
		return 0, fmt.Errorf("failed to create team: %v", txErr)
	}

	// 7. 添加CEO成员
	ceoMember := &TeamMember{
		TeamId: team.Id,
		UserId: ceoUser.Id,
		Role:   RoleCEO,
		Status: TeamMemberStatusActive,
	}
	if txErr = ceoMember.CreateWithTx(tx); txErr != nil {
		return 0, fmt.Errorf("failed to create CEO team member: %v", txErr)
	}

	// 8. 添加配偶作为CFO（如果存在）
	if txErr = addSpouseAsCFO(tx, family, ceoUser, team.Id); txErr != nil {
		return 0, txErr
	}

	// 9. 为亲友团创建星茶账户（余额初始化为0，预备金在入围时按需转入）
	if txErr = createTeamAccountWithinTx(tx, team.Id); txErr != nil {
		return 0, fmt.Errorf("failed to create team star tea account: %v", txErr)
	}

	// 10. 返回亲友团ID
	return team.Id, nil
}

// AddFamilyMemberToFriendTeam 将确认加入家庭的用户添加为该家庭亲友团的成员。
// 亲友团不存在时不创建，由用户自行到家庭详情页创建；已是正常成员时不重复添加；
// 曾退出过的成员则恢复为正常状态，并保留原有角色。
func AddFamilyMemberToFriendTeam(familyId, userId int) error {
	if familyId == FamilyIdUnknown || userId == 0 {
		return fmt.Errorf("invalid familyId or userId")
	}

	team := Team{Abbreviation: fmt.Sprintf("%d亲友团", familyId)}
	if err := team.GetByAbbreviation(); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		return fmt.Errorf("failed to get friend team of family %d: %v", familyId, err)
	}

	teamMember, err := GetMemberByTeamIdUserId(team.Id, userId)
	if err == nil {
		if teamMember.Status == TeamMemberStatusActive {
			return nil
		}
		teamMember.Status = TeamMemberStatusActive
		if err := teamMember.UpdateRoleStatus(); err != nil {
			return fmt.Errorf("failed to reactivate friend team member %d: %v", userId, err)
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("failed to check friend team member %d: %v", userId, err)
	}

	teamMember = TeamMember{
		TeamId: team.Id,
		UserId: userId,
		Role:   RoleTaster,
		Status: TeamMemberStatusActive,
	}
	if err := teamMember.Create(); err != nil {
		return fmt.Errorf("failed to add user %d to friend team %d: %v", userId, team.Id, err)
	}
	return nil
}

// createTeamAccountWithinTx 在事务内为团队创建星茶账户
func createTeamAccountWithinTx(tx *sql.Tx, teamId int) error {
	// 检查账户是否已存在
	var exists bool
	err := tx.QueryRow("SELECT EXISTS(SELECT 1 FROM tea.team_accounts WHERE team_id = $1)", teamId).Scan(&exists)
	if err != nil {
		return fmt.Errorf("检查团队星茶账户存在性失败: %v", err)
	}

	if !exists {
		// 创建星茶账户（余额初始化为0）
		now := time.Now()
		err = tx.QueryRow(`
			INSERT INTO tea.team_accounts (team_id, balance_milligrams, status, created_at, updated_at)
			VALUES ($1, 0, 'normal', $2, $3)
			RETURNING id`,
			teamId, now, now).Scan(new(int))
		if err != nil {
			return fmt.Errorf("创建团队星茶账户失败: %v", err)
		}
	}

	return nil
}

// addSpouseAsCFO 添加配偶作为CFO成员
func addSpouseAsCFO(tx *sql.Tx, family Family, ceoUser User, teamId int) error {
	// 检查是否为单人家庭
	isOnlyOneMember, err := family.IsOnlyOneMember()
	if err != nil {
		return fmt.Errorf("failed to check family members: %v", err)
	}

	if isOnlyOneMember {
		return nil // 单人家庭，不需要添加配偶
	}

	// 查找配偶
	spouse, err := findSpouse(family.Id, ceoUser.Gender)
	if err != nil {
		return fmt.Errorf("failed to find spouse: %v", err)
	}

	// 如果找到配偶且不是CEO本人，则添加为CFO
	if spouse.UserId != 0 && spouse.UserId != ceoUser.Id {
		cfoMember := &TeamMember{
			TeamId: teamId,
			UserId: spouse.UserId,
			Role:   RoleCFO,
			Status: TeamMemberStatusActive,
		}
		if err := cfoMember.CreateWithTx(tx); err != nil {
			return fmt.Errorf("failed to create CFO team member: %v", err)
		}
	}

	return nil
}

// findSpouse 查找配偶
func findSpouse(familyId int, ceoGender Gender) (FamilyMember, error) {
	var spouse FamilyMember

	// 根据CEO性别确定查找顺序；未申报性别时按丈夫优先的固定顺序尝试，
	// 不再把“非男”一概当成妻子。
	var firstRole, secondRole int
	switch ceoGender {
	case GenderMale:
		firstRole = FamilyMemberRoleWife
		secondRole = FamilyMemberRoleHusband
	case GenderFemale:
		firstRole = FamilyMemberRoleHusband
		secondRole = FamilyMemberRoleWife
	default:
		firstRole = FamilyMemberRoleHusband
		secondRole = FamilyMemberRoleWife
	}

	// 尝试第一种角色
	spouse = FamilyMember{FamilyId: familyId, Role: firstRole}
	if err := spouse.GetByRoleFamilyId(); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return FamilyMember{}, err
	}

	// 如果没找到，尝试第二种角色（处理同性配偶情况）
	if spouse.UserId == 0 {
		spouse = FamilyMember{FamilyId: familyId, Role: secondRole}
		if err := spouse.GetByRoleFamilyId(); err != nil && !errors.Is(err, sql.ErrNoRows) {
			return FamilyMember{}, err
		}
	}

	return spouse, nil
}

// fetchFreelancerTeam 从数据库获取自由者团队（无缓存）
func fetchFreelancerTeam(ctx context.Context) (Team, error) {

	const query = `SELECT id, uuid, name, mission, founder_id, created_at, class, nature,
	               abbreviation, logo, is_private, updated_at, tags, primary_industry_tag_id, industry_path 
	               FROM teams WHERE id = $1`

	var team Team
	err := DB.QueryRowContext(ctx, query, TeamIdFreelancer).Scan(
		&team.Id, &team.Uuid, &team.Name, &team.Mission,
		&team.FounderId, &team.CreatedAt, &team.Class, &team.Nature,
		&team.Abbreviation, &team.Logo, &team.IsPrivate, &team.UpdatedAt, &team.Tags,
		&team.PrimaryIndustryTagID, &team.IndustryPath,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Team{}, fmt.Errorf("freelancer team not found")
		}
		return Team{}, fmt.Errorf("failed to query freelancer team: %w", err)
	}

	return team, nil
}

// GetFreelancerTeam 获取缓存的自由者团队（线程安全）
func GetFreelancerTeam(ctx context.Context) (Team, error) {
	freelancerTeamOnce.Do(func() {
		util.Debug("Initializing freelancer team cache")
		freelancerTeam, freelancerTeamErr = fetchFreelancerTeam(ctx)
	})
	return freelancerTeam, freelancerTeamErr
}

// IsTeamActiveMember 检查用户是否是团队成员正常状态TeamMemberStatusActive(1)
func IsTeamActiveMember(userId, teamId int) (bool, error) {
	var count int
	err := DB.QueryRow(`
		SELECT COUNT(*) FROM team_members 
		WHERE team_id = $1 AND user_id = $2 AND status = $3
	`, teamId, userId, TeamMemberStatusActive).Scan(&count)

	if err != nil {
		return false, err
	}

	return count > 0, nil
}

// 根据团队创建人FounderId获取User信息
// AWS CodeWhisperer assist in writing
func (team *Team) Founder() (user User, err error) {
	user = User{}
	err = DB.QueryRow("SELECT id, uuid, name, family_name, given_name, alias_name, email, created_at, biography, role, gender, avatar, updated_at FROM users WHERE id = $1", team.FounderId).
		Scan(&user.Id, &user.Uuid, &user.Name, &user.FamilyName, &user.GivenName, &user.AliasName, &user.Email, &user.CreatedAt, &user.Biography, &user.Role, &user.Gender, &user.Avatar, &user.UpdatedAt)
	user.NormalizeNameFields()
	return
}

// team.CEO() 获取$事业茶团CEO成员资料（仅正常状态status=1），返回User结构体
func (team *Team) CEO() (user User, err error) {
	teamMember, err := team.GetTeamMemberByRole(RoleCEO)
	if err != nil {
		return user, err
	}
	if teamMember.UserId == 0 {
		return user, fmt.Errorf("CEO not found for team id: %d", team.Id)
	}
	err = DB.QueryRow("SELECT id, uuid, name, family_name, given_name, alias_name, email, created_at, biography, role, gender, avatar, updated_at FROM users WHERE id = $1", teamMember.UserId).
		Scan(&user.Id, &user.Uuid, &user.Name, &user.FamilyName, &user.GivenName, &user.AliasName, &user.Email, &user.CreatedAt, &user.Biography, &user.Role, &user.Gender, &user.Avatar, &user.UpdatedAt)
	user.NormalizeNameFields()
	return
}

// GetGroupIdByTeamId 根据团队id获取团队所加入的集团id,
// 因为一个团队限制只能加入一个集团，所以当前团队可能或者没有加入某个集团，如果没有，返回空记录错误
func GetGroupIdByTeamId(teamId int) (groupId int, err error) {
	// 检查团队是否存在加入集团记录
	ok, err := HasEverJoinedGroup(teamId)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, fmt.Errorf("team %d has not joined any group", teamId)
	}
	// 获取团队所属的集团ID
	err = DB.QueryRow("SELECT group_id FROM group_members WHERE team_id = $1 AND status = $2", teamId, GroupMemberStatusActive).Scan(&groupId)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("team %d has not joined any group", teamId)
		}
		return 0, fmt.Errorf("failed to query group ID for team %d: %w", teamId, err)
	}

	return groupId, nil
}
