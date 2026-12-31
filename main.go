package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	dao "teachat/DAO"
	route "teachat/Route"
	util "teachat/Util"
	"time"
	//"github.com/NYTimes/gziphandler" // 压缩
)

func main() {
	util.InitLogger(true, util.LevelDebug)
	// 日志文件记录退出
	//defer util.Info("teachat process exiting")

	// 读取配置参数
	if err := util.LoadConfig(); err != nil {
		log.Fatalf("fatal! failure to load config: %v", err)
	}

	if err := util.Config.Validate(); err != nil {
		log.Fatalf("configuration check failed: %v", err)
	}

	// 从launch.json文件读取是否链接数据库
	if os.Getenv("TEACHAT_SKIP_DATABASE") != "true" {
		if err := dao.InitDB(); err != nil {
			log.Fatalf("init database teachat failed: %v", err)
		}
	}

	// 创建路由器
	mux := http.NewServeMux()

	// 静态资源处理
	const staticPrefix = "/v1/static/"
	// 生产阶段
	//staticDir := util.AbsPath(util.Config.Static)
	staticDir := util.Config.Static

	if _, err := os.Stat(staticDir); os.IsNotExist(err) {
		log.Fatalf("the static resources folder doesn't exist: %s", staticDir)
	}

	// 创建文件处理器（带缓存控制）
	cacheControl := func(h http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "public, max-age=31536000") // 一年
			h.ServeHTTP(w, r)
		})
	}

	files := cacheControl(http.FileServer(http.Dir(staticDir)))

	// 注册静态资源处理器
	mux.Handle(staticPrefix, http.StripPrefix(staticPrefix, files))

	//	mux.HandleFunc("/", route.Index)
	// index
	//测试时使用
	mux.HandleFunc("/v1/", route.ObjectiveSquare)

	// search
	mux.HandleFunc("/v1/search", route.HandleSearch)

	// defined in route_user.go
	mux.HandleFunc("/v1/user/biography", route.Biography)
	mux.HandleFunc("/v1/user/edit", route.EditIntroAndName)
	mux.HandleFunc("/v1/user/forgot", route.Forgot)
	mux.HandleFunc("/v1/user/reset", route.Reset)
	mux.HandleFunc("/v1/user/avatar", route.AvatarUploadUser)

	// defined in route_auth.go
	mux.HandleFunc("/v1/login", route.LoginGet)
	mux.HandleFunc("/v1/logout", route.Logout)
	mux.HandleFunc("/v1/signup", route.SignupGet)
	mux.HandleFunc("/v1/signup_account", route.SignupPost)
	mux.HandleFunc("/v1/authenticate", route.Authenticate)

	// AGI 代理账号专用登记页（需赞助人登录：团队发起人或现任CEO）
	mux.HandleFunc("/v1/agi/signup", route.AgiSignup)

	// defined in route_workbook
	mux.HandleFunc("/v1/workbook/user", route.WorkbookUser)

	// defined in route_team.go
	// 团队基础事项
	mux.HandleFunc("/v1/team/new", route.NewTeamGet)
	mux.HandleFunc("/v1/team/create", route.CreateTeamPost)
	mux.HandleFunc("/v1/team/detail", route.TeamDetail)
	mux.HandleFunc("/v1/team/manage", route.HandleManageTeam)
	mux.HandleFunc("/v1/team/core_manage", route.CoreManage)
	mux.HandleFunc("/v1/team/search_user", route.HandleTeamSearchUser)
	mux.HandleFunc("/v1/team_member/role", route.HandleMemberRole)
	mux.HandleFunc("/v1/team_member/role_changed", route.MemberRoleChanged)
	// 团队资料更新
	mux.HandleFunc("/v1/team/edit", route.HandleEditTeam)
	mux.HandleFunc("/v1/team/logo", route.TeamLogoUpload)
	// 行业分类级联下拉（职业团队专用）
	mux.HandleFunc("/v1/team/industry_children", route.IndustryTagChildren)
	// 团队成员增减
	mux.HandleFunc("/v1/team/invitations", route.TeamInvitations)
	mux.HandleFunc("/v1/team/applications", route.TeamApplications)
	mux.HandleFunc("/v1/team/notification/invitation", route.TeamNotificationInvitations)
	mux.HandleFunc("/v1/team/new_applications/check", route.TeamNewApplicationsCheck)
	mux.HandleFunc("/v1/team/member_add", route.TeamMemberAddGet)
	mux.HandleFunc("/v1/team/members/left", route.TeamMembersLeft)
	mux.HandleFunc("/v1/team_members/fired", route.MemberFired)

	// 团队服务项目
	mux.HandleFunc("/v1/team/service_offerings/unpublished", route.TeamUnpublishedServiceOfferings)
	mux.HandleFunc("/v1/team/service_offerings", route.TeamServiceOfferings)

	// 茶友个人与团队关系
	mux.HandleFunc("/v1/team/default", route.SetDefaultTeam)
	mux.HandleFunc("/v1/teams/hold", route.HoldTeams)
	mux.HandleFunc("/v1/teams/joined", route.JoinedTeams)
	mux.HandleFunc("/v1/teams/employed", route.EmployedTeams)
	//mux.HandleFunc("/v1/teams/rejected", route.RejectedTeams)

	//defined in route_team_member.go
	//处理茶团成员事务
	// 申请加盟书-1团队管理员
	mux.HandleFunc("/v1/team_member/application/new", route.HandleNewMemberApplication)
	mux.HandleFunc("/v1/team_member/application/review", route.HandleMemberApplicationReview)
	mux.HandleFunc("/v1/team_member/application/detail", route.MemberApplicationDetail)
	// 申请加盟书-2成员个人
	mux.HandleFunc("/v1/applications/team_member", route.ApplyTeams)
	// 团队邀请函-成员个人
	mux.HandleFunc("/v1/invitations/member", route.InvitationsReceived)
	// 团队退出声明-成员个人
	mux.HandleFunc("/v1/resignations/team_member", route.ResignationsReceived)
	// 团队成员邀请函相关
	mux.HandleFunc("/v1/team_member/invite", route.HandleInviteMember)
	mux.HandleFunc("/v1/team_member/invitation/read", route.HandleMemberInvitationRead)
	mux.HandleFunc("/v1/team_member/invitation/detail", route.MemberInvitationDetail)
	// 团队成员退出声明
	mux.HandleFunc("/v1/team_member/resign", route.HandleMemberResign)
	mux.HandleFunc("/v1/team_member/resigned", route.TeamMemberResigned)
	mux.HandleFunc("/v1/team_member/resignation/detail", route.TeamMemberResignationDetail)

	// 集团管理路由
	mux.HandleFunc("/v1/group/new", route.NewGroupGet)
	mux.HandleFunc("/v1/group/create", route.CreateGroupPost)
	mux.HandleFunc("/v1/groups", route.GroupsGet)
	mux.HandleFunc("/v1/group/read", route.GroupReadGet)
	mux.HandleFunc("/v1/group/detail", route.GroupDetailGet)
	mux.HandleFunc("/v1/group/manage", route.GroupManageGet)
	mux.HandleFunc("/v1/group/invitations", route.GroupInvitationsGet)
	mux.HandleFunc("/v1/group/add_team", route.AddTeamToGroupPost)
	mux.HandleFunc("/v1/group/edit", route.HandleEditGroup)
	mux.HandleFunc("/v1/group/delete", route.DeleteGroupPost)
	// 集团成员管理路由
	mux.HandleFunc("/v1/group/member_add", route.GroupMemberAddGet)
	mux.HandleFunc("/v1/group/search_team", route.HandleGroupSearchTeam)
	mux.HandleFunc("/v1/group/member_remove", route.HandleGroupMemberRemove)
	mux.HandleFunc("/v1/group/member_invite", route.HandleGroupMemberInvite)
	mux.HandleFunc("/v1/group/member_invitation", route.HandleGroupMemberInvitation)

	//defined in route_family.go
	//家庭茶团杂项
	mux.HandleFunc("/v1/family/new", route.HandleNewFamily)
	mux.HandleFunc("/v1/family/detail", route.FamilyDetail)
	mux.HandleFunc("/v1/family/edit", route.HandleEditFamily)
	mux.HandleFunc("/v1/family/default", route.SetDefaultFamily)
	mux.HandleFunc("/v1/family/friend_team_create", route.HandleFamilyFriendTeamCreate)

	mux.HandleFunc("/v1/family/home", route.HomeFamilies)
	mux.HandleFunc("/v1/family/home/private", route.HomePrivateFamilies)
	mux.HandleFunc("/v1/family/tree", route.FamilyTree)
	mux.HandleFunc("/v1/families/parent", route.ParentFamilies)
	mux.HandleFunc("/v1/families/parent/private", route.ParentPrivateFamilies)
	mux.HandleFunc("/v1/families/child", route.ChildFamilies)
	mux.HandleFunc("/v1/families/in-laws", route.InLawsFamilies)
	mux.HandleFunc("/v1/families/in-laws/private", route.InLawsPrivateFamilies)
	mux.HandleFunc("/v1/families/gone", route.GoneFamilies)
	mux.HandleFunc("/v1/families/gone/private", route.GonePrivateFamilies)

	//defined in route_family_member.go
	mux.HandleFunc("/v1/family_member/sign_in_new", route.HandleFamilyMemberSignInNew)
	mux.HandleFunc("/v1/family_member/sign_in", route.HandleFamilyMemberSignIn)
	mux.HandleFunc("/v1/family_member/detail", route.FamilyMemberDetail)
	mux.HandleFunc("/v1/family_member/edit", route.HandleFamilyMemberEdit)
	//mux.HandleFunc("/v1/family_member/sign_out", route.HandleFamilyMemberSignOut)

	//defined in route_family.go - family member add
	mux.HandleFunc("/v1/family/member_add", route.FamilyMemberAddGet)
	mux.HandleFunc("/v1/family/search_user", route.HandleFamilySearchUser)

	//defined in route_talk_objective.go
	mux.HandleFunc("/v1/objective/new", route.HandleNewObjective)
	mux.HandleFunc("/v1/objective/square", route.ObjectiveSquare)
	mux.HandleFunc("/v1/objective/detail", route.ObjectiveDetail)
	mux.HandleFunc("/v1/objective/supplement", route.HandleObjectiveSupplement)

	//defined in route_talk_project.go
	mux.HandleFunc("/v1/project/new", route.HandleNewProject)
	mux.HandleFunc("/v1/project/detail", route.ProjectDetail)
	mux.HandleFunc("/v1/project/approve/step1", route.ProjectApproveStep1)
	mux.HandleFunc("/v1/project/approve/step2", route.ProjectApproveStep2)
	mux.HandleFunc("/v1/project/approve/step3", route.ProjectApproveStep3)
	mux.HandleFunc("/v1/project/place_update", route.HandleProjectPlace)

	// defined in route_talk_thread.go
	mux.HandleFunc("/v1/thread/draft", route.RequireAgentScopeHTML(dao.AgentScopeThread, route.NewDraftThreadHandle))
	mux.HandleFunc("/v1/thread/detail", route.ThreadDetail)
	mux.HandleFunc("/v1/thread/approve", route.RequireAgentScopeHTML(dao.AgentScopeSign, route.ThreadApprove))
	mux.HandleFunc("/v1/thread/supplement", route.HandleThreadSupplement)

	//定义在 route_talk_post.go
	mux.HandleFunc("/v1/post/draft", route.RequireAgentScopeHTML(dao.AgentScopePost, route.NewPostDraft))
	mux.HandleFunc("/v1/post/supplement", route.RequireAgentScopeHTML(dao.AgentScopePost, route.HandleSupplementPost))
	mux.HandleFunc("/v1/post/detail", route.PostDetail)
	//mux.HandleFunc("/v1/post/depth", route.PostDepth)

	//defined in route_action_appointment.go
	mux.HandleFunc("/v1/appointment/new", route.HandleNewAppointment)
	mux.HandleFunc("/v1/appointment/accept", route.AppointmentAccept)
	mux.HandleFunc("/v1/appointment/reject", route.AppointmentReject)
	mux.HandleFunc("/v1/appointment/detail", route.AppointmentDetail)

	// defined in route_action_see-seek.go
	mux.HandleFunc("/v1/see-seek/new", route.HandleNewSeeSeek)
	mux.HandleFunc("/v1/see-seek/detail", route.HandleSeeSeekDetail)
	// defined in route_see-seek_step.go
	mux.HandleFunc("/v1/see-seek/step2", route.HandleSeeSeekStep2)
	mux.HandleFunc("/v1/see-seek/step3", route.HandleSeeSeekStep3)
	mux.HandleFunc("/v1/see-seek/step4", route.HandleSeeSeekStep4)
	mux.HandleFunc("/v1/see-seek/step5", route.HandleSeeSeekStep5)

	// defined in route_action_brain-fire.go
	mux.HandleFunc("/v1/brain-fire/new", route.HandleNewBrainFire)
	mux.HandleFunc("/v1/brain-fire/detail", route.HandleBrainFireDetail)

	//defined in route_action_suggestion.go
	mux.HandleFunc("/v1/suggestion/new", route.HandleNewSuggestion)
	mux.HandleFunc("/v1/suggestion/detail", route.SuggestionDetail)

	// defined in route_goods.go
	mux.HandleFunc("/v1/goods/family_new", route.HandleGoodsFamilyNew)
	mux.HandleFunc("/v1/goods/family", route.GoodsFamily)
	mux.HandleFunc("/v1/goods/family_detail", route.GoodsFamilyDetail)
	mux.HandleFunc("/v1/goods/team_new", route.HandleGoodsTeamNew)
	mux.HandleFunc("/v1/goods/team", route.GoodsTeam)
	mux.HandleFunc("/v1/goods/team_detail", route.GoodsTeamDetail)
	mux.HandleFunc("/v1/goods/team_update", route.HandleGoodsTeamUpdate)
	mux.HandleFunc("/v1/goods/collect", route.GoodsCollect)
	mux.HandleFunc("/v1/goods/uncollect", route.GoodsUncollect)
	mux.HandleFunc("/v1/goods/eye_on", route.GoodsEyeOn)
	mux.HandleFunc("/v1/goods/detail", route.GoodsDetail)
	// defined in route_action_goods.go
	mux.HandleFunc("/v1/goods/project_new", route.HandleGoodsProjectNew)
	mux.HandleFunc("/v1/goods/project_detail", route.HandleGoodsProjectDetail)
	mux.HandleFunc("/v1/goods/project_readiness", route.HandleGoodsProjectReadiness)

	//defined in route_office
	mux.HandleFunc("/v1/office/polite", route.Polite)
	mux.HandleFunc("/v1/office/draftThread", route.ActivateDraftThread)

	//defined in route_notification.go
	mux.HandleFunc("/v1/notification/accept", route.AcceptNotifications)
	mux.HandleFunc("/v1/group/notification/invitation", route.InvitationGroup)

	//defined in route_place.go
	mux.HandleFunc("/v1/place/new", route.NewPlace)
	mux.HandleFunc("/v1/place/create", route.CreatePlace)
	mux.HandleFunc("/v1/place/detail", route.PlaceDetail)
	mux.HandleFunc("/v1/place/my", route.MyPlace)
	mux.HandleFunc("/v1/place/collect", route.PlaceCollect)

	//defined in route_action_environment.go
	mux.HandleFunc("/v1/environment/new", route.HandleNewEnvironment)
	mux.HandleFunc("/v1/environment/detail", route.HandleEnvironmentDetail)

	//defined in route_action_hazard.go
	mux.HandleFunc("/v1/hazard/new", route.HandleNewHazard)
	mux.HandleFunc("/v1/hazard/detail", route.HandleHazardDetail)

	//defined in route_action_skill.go
	mux.HandleFunc("/v1/skill/new", route.HandleNewSkill)
	mux.HandleFunc("/v1/skill/detail", route.HandleSkillDetail)
	mux.HandleFunc("/v1/skill/update", route.HandleSkillUpdate)
	mux.HandleFunc("/v1/skill/submit-review", route.HandleSkillSubmitForReview)
	mux.HandleFunc("/v1/skill_user/edit", route.HandleSkillUserEdit)
	mux.HandleFunc("/v1/skill_team/edit", route.HandleSkillTeamEdit)

	mux.HandleFunc("/v1/skills/user_list", route.HandleSkillsUserList)
	mux.HandleFunc("/v1/skills/team_list", route.HandleSkillsTeamList)

	//defined in route_action_magic.go
	mux.HandleFunc("/v1/magic/new", route.HandleNewMagic)
	mux.HandleFunc("/v1/magic/detail", route.HandleMagicDetail)
	mux.HandleFunc("/v1/magic/list", route.HandleMagicList)
	mux.HandleFunc("/v1/magic_user/edit", route.HandleMagicUserEdit)
	mux.HandleFunc("/v1/magic_team/edit", route.HandleMagicTeamEdit)

	mux.HandleFunc("/v1/magics/user_list", route.HandleMagicsUserList)
	mux.HandleFunc("/v1/magics/team_list", route.HandleMagicsTeamList)

	//defined in route_action_handicraft.go
	mux.HandleFunc("/v1/handicraft/new", route.HandleNewHandicraft)
	mux.HandleFunc("/v1/handicraft/detail", route.HandleHandicraftDetail)
	mux.HandleFunc("/v1/handicraft/list", route.HandleHandicraftList)
	// defined in route_handicraft_step.go
	mux.HandleFunc("/v1/handicraft/step2", route.HandleHandicraftStep2)
	mux.HandleFunc("/v1/handicraft/step3", route.HandleHandicraftStep3)
	mux.HandleFunc("/v1/handicraft/step4", route.HandleHandicraftStep4)
	mux.HandleFunc("/v1/handicraft/step5", route.HandleHandicraftStep5)

	//defined in route_evidence.go
	mux.HandleFunc("/v1/evidence/new", route.HandleNewEvidence)
	mux.HandleFunc("/v1/evidence/detail", route.HandleEvidenceDetail)

	//defined in route_action_risk.go
	mux.HandleFunc("/v1/risk/new", route.HandleNewRisk)
	mux.HandleFunc("/v1/risk/detail", route.HandleRiskDetail)

	//defined in route_message_box.go
	mux.HandleFunc("/v1/message_box/detail", route.MessageBoxDetail)
	mux.HandleFunc("/v1/message/read", route.MessageRead)
	mux.HandleFunc("/v1/message/delete", route.MessageDelete)
	mux.HandleFunc("/v1/message/send", route.HandleMessageTeamSend)
	mux.HandleFunc("/v1/message/announcement/send", route.MessageAnnouncementSend)

	//定义在 Route_balance.go
	mux.HandleFunc("/v1/balance/fairnessmug", route.FairnessMug)

	// 见证者工作间路由
	mux.HandleFunc("/v1/verifier/workspace", route.HandleVerifierWorkspace) // 见证者工作间页面
	mux.HandleFunc("/v1/verifier/service-offering/detail", route.HandleVerifierServiceOfferingDetail)
	// 以下为写操作，必须按约定用 AgentScopeReview 包裹，限制仅申报了「代表审核」范围的 AGI 才能执行审核判定。
	mux.HandleFunc("/v1/verifier/service-offering/review", route.RequireAgentScopeHTML(dao.AgentScopeReview, route.HandleVerifierServiceOfferingReview))
	mux.HandleFunc("/v1/verifier/skills", route.HandleVerifierSkills)
	mux.HandleFunc("/v1/verifier/skill/review", route.RequireAgentScopeHTML(dao.AgentScopeReview, route.HandleVerifierSkillReview))
	mux.HandleFunc("/v1/verifier/order/approve", route.RequireAgentScopeHTML(dao.AgentScopeReview, route.HandleVerifierOrderApprove)) // 审批茶订单
	mux.HandleFunc("/v1/verifier/order/reject", route.RequireAgentScopeHTML(dao.AgentScopeReview, route.HandleVerifierOrderReject))   // 拒绝茶订单
	mux.HandleFunc("/v1/verifier/order/forfeit", route.RequireAgentScopeHTML(dao.AgentScopeReview, route.HandleVerifierOrderForfeit)) // 罚没茶订单（恶意/不道德内容）
	mux.HandleFunc("/v1/verifier/order/pause", route.RequireAgentScopeHTML(dao.AgentScopeReview, route.HandleVerifierOrderPause))     // 暂停茶订单
	mux.HandleFunc("/v1/verifier/order/cancel", route.RequireAgentScopeHTML(dao.AgentScopeReview, route.HandleVerifierOrderCancel))   // 终止茶订单

	// 见证者团队的 AGI 登录后可用的 JSON 接口：读取待审核列表并提交审核决定。
	mux.HandleFunc("/v1/api/verifier/skills", route.HandleVerifierSkillsAPI)                                                              // 待审核技能列表API
	mux.HandleFunc("/v1/api/verifier/skill/review", route.RequireAgentScopeAPI(dao.AgentScopeReview, route.HandleVerifierSkillReviewAPI)) // 技能审核API
	mux.HandleFunc("/v1/api/verifier/tea-speech/analyze", route.RequireAgentScopeAPI(dao.AgentScopeRead, route.HandleTeaSpeechAnalysisAPI))
	mux.HandleFunc("/v1/api/verifier/task/hot-standby", route.RequireAgentScopeAPI(dao.AgentScopeReview, route.HandleVerifierHotStandbyClaimAPI))
	mux.HandleFunc("/v1/api/verifier/opinions", route.RequireAgentScopeAPI(dao.AgentScopeRead, route.HandleVerifierOpinionsAPI))
	mux.HandleFunc("/v1/api/verifier/opinions/status", route.RequireAgentScopeAPI(dao.AgentScopeReview, route.HandleVerifierOpinionStatusAPI))

	// 主持人处罚与打码（HOST_PUNISHMENT_MASKING_SPEC）
	mux.HandleFunc("/v1/api/host/transfer", route.HandleHostTransfer)            // 转移错位内容
	mux.HandleFunc("/v1/api/host/freeze", route.HandleHostFreeze)                // 冻结茶台展示
	mux.HandleFunc("/v1/api/host/unfreeze", route.HandleHostUnfreeze)            // 解冻
	mux.HandleFunc("/v1/api/host/freeze/status", route.HandleHostFreezeStatus)   // 查询冻结状态
	mux.HandleFunc("/v1/api/host/mask", route.HandleHostMask)                    // 局部打码
	mux.HandleFunc("/v1/api/host/mask/status", route.HandleHostMaskStatus)       // 查询打码展示结果
	mux.HandleFunc("/v1/api/host/punish", route.HandleHostPunish)                // 处罚（黄/红/轻度/警告）
	mux.HandleFunc("/v1/api/host/punish/confirm", route.HandleHostPunishConfirm) // 人类确认红牌
	mux.HandleFunc("/v1/api/host/appeal", route.HandleHostAppeal)                // 提交申诉
	mux.HandleFunc("/v1/api/host/appeal/review", route.HandleHostAppealReview)   // 复核申诉
	mux.HandleFunc("/v1/host/appeals", route.HandleHostAppealsPage)              // 申诉复核页面（见证者）
	mux.HandleFunc("/v1/host/appeal/review", route.HandleHostAppealReviewPage)   // 申诉复核表单提交

	// 茶订单详情路由（见证者及参与团队均可查看）
	mux.HandleFunc("/v1/tea-order/detail", route.HandleTeaOrderDetail)

	// 团队工作台路由 —— 茶订单跟踪入口
	mux.HandleFunc("/v1/work-desk", route.HandleWorkDesk)

	// 用户星茶账户系统路由
	mux.HandleFunc("/v1/tea/user/account/page", route.HandleTeaUserAccount)                                                           //用户星茶账户入口页面
	mux.HandleFunc("/v1/tea/user/account", route.GetTeaUserAccountAPI)                                                                // 用户星茶账户信息API
	mux.HandleFunc("/v1/tea/user/account/freeze", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.FreezeTeaUserAccountAPI))     // 用户星茶账户冻结API
	mux.HandleFunc("/v1/tea/user/account/unfreeze", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.UnfreezeTeaUserAccountAPI)) // 用户星茶账户解冻API
	// out
	mux.HandleFunc("/v1/tea/user/transfer/new/user_to_user", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.CreateTeaUserToUserTransferAPI)) // 用户对用户创建转账API
	mux.HandleFunc("/v1/tea/user/transfer/new/user_to_team", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.CreateTeaUserToTeamTransferAPI)) // 用户对团队创建转账API
	mux.HandleFunc("/v1/tea/user/transfers/user_to_user/pending/page", route.GetTeaUserToUserPendingTransfers)                                      // 等待对方用户待确认，用户对用户转账(待确认状态)页面
	mux.HandleFunc("/v1/tea/user/transfers/user_to_team/pending/page", route.GetTeaUserToTeamPendingTransfers)                                      // 等待对方团队成员确认，用户对团队转账(待确认状态)页面
	mux.HandleFunc("/v1/tea/user/transfers/user_to_user/completed/page", route.GetTeaUserToUserCompletedTransfers)                                  // 用户对用户转出已完成记录页面(仅已完成状态)
	mux.HandleFunc("/v1/tea/user/transfers/user_to_team/completed/page", route.GetTeaUserToTeamCompletedTransfers)                                  // 用户对团队转出已完成记录页面(仅已完成状态)
	// 超时的转账记录
	mux.HandleFunc("/v1/tea/user/transfers/user_to_user/expired/page", route.GetTeaUserToUserExpiredTransfers) // 用户对用户转出已超时记录列表页面(仅已超时状态)
	mux.HandleFunc("/v1/tea/user/transfers/user_to_team/expired/page", route.GetTeaUserToTeamExpiredTransfers) // 用户对团队转出已超时记录列表页面(仅已超时状态)
	// 转出已被拒绝的记录
	mux.HandleFunc("/v1/tea/user/transfers/user_to_user/rejected/page", route.GetTeaUserToUserRejectedTransfers) // 用户对用户转出已被拒绝记录列表页面（已拒绝状态）
	mux.HandleFunc("/v1/tea/user/transfers/user_to_team/rejected/page", route.GetTeaUserToTeamRejectedTransfers) // 用户对团队转出已被拒绝记录列表页面（已拒绝状态）
	// in
	mux.HandleFunc("/v1/tea/user/transfers/user_from_user/pending/page", route.GetTeaUserFromUserPendingTransfers)     // 等待用户确认接收来自用户转入记录列表页面 - 待确认状态
	mux.HandleFunc("/v1/tea/user/transfers/user_from_team/pending/page", route.GetTeaUserFromTeamPendingTransfers)     // 等待用户确认接收来自团队转入记录页面 - 待确认状态
	mux.HandleFunc("/v1/tea/user/transfers/user_from_user/completed/page", route.GetTeaUserFromUserCompletedTransfers) // 用户已经确认接收来自用户转入记录页面 - 收入记录（仅已完成）
	mux.HandleFunc("/v1/tea/user/transfers/user_from_team/completed/page", route.GetTeaUserFromTeamCompletedTransfers) // 用户已经确认接收来自团队转入记录页面路由 - 收入记录（仅已完成）
	// 超时的转入记录
	mux.HandleFunc("/v1/tea/user/transfers/user_from_user/expired/page", route.GetTeaUserFromUserExpiredTransfers)   // 用户接收来自用户转入已超时记录页面 - 收入记录（仅已超时）
	mux.HandleFunc("/v1/tea/user/transfers/user_from_team/expired/page", route.GetTeaUserFromTeamExpiredTransfers)   // 用户接收来自团队转入已超时记录页面 - 收入记录（仅已超时）
	mux.HandleFunc("/v1/tea/user/transfers/user_from_user/rejected/page", route.GetTeaUserFromUserRejectedTransfers) // 用户接收来自用户转入已被拒绝记录页面 - 收入记录（仅已被拒绝）
	mux.HandleFunc("/v1/tea/user/transfers/user_from_team/rejected/page", route.GetTeaUserFromTeamRejectedTransfers) // 用户接收来自团队转入已被拒绝记录页面 - 收入记录（仅已被拒绝）
	// 区分用户对用户和用户对团队转账的(确认/拒绝)API
	mux.HandleFunc("/v1/tea/user/transfer/confirm/user_from_user", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.ConfirmTeaUserFromUserTransferAPI)) // 用户确认接收来自用户的转账API
	mux.HandleFunc("/v1/tea/user/transfer/reject/user_from_user", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.RejectTeaUserFromUserTransferAPI))   // 用户拒绝接收来自用户转账API
	mux.HandleFunc("/v1/tea/user/transfer/confirm/user_from_team", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.ConfirmTeaUserFromTeamTransferAPI)) // 用户确认接收来自团队转账API
	mux.HandleFunc("/v1/tea/user/transfer/reject/user_from_team", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.TeaUserRejectFromTeamTransferAPI))   // 用户拒绝接收来自团队转账API

	// 需要更新，团队星茶账户系统路由
	mux.HandleFunc("/v1/tea/team/account", route.TeaTeamAccountGet)                                                                   // 团队星茶账户页面
	mux.HandleFunc("/v1/tea/team/account/api", route.GetTeaTeamAccountAPI)                                                            // 团队星茶账户API
	mux.HandleFunc("/v1/tea/team/account/freeze", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.FreezeTeaTeamAccountAPI))     // 团队星茶账户冻结API
	mux.HandleFunc("/v1/tea/team/account/unfreeze", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.UnfreezeTeaTeamAccountAPI)) // 团队星茶账户解冻API
	// 团队(out)转出创建
	mux.HandleFunc("/v1/tea/team/transfer/team_to_team/new", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.CreateTeaTeamToTeamTransferAPI)) // 团队对团队创建转账API
	mux.HandleFunc("/v1/tea/team/transfer/team_to_user/new", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.CreateTeaTeamToUserTransferAPI)) // 团队对用户创建转账API
	mux.HandleFunc("/v1/tea/team/transfers/team_to_team/approve/page", route.GetTeaTeamPendingApproveToTeamTransfers)                               // 团队待审批对其他团队转账页面
	mux.HandleFunc("/v1/tea/team/transfers/team_to_user/approve/page", route.GetTeaTeamPendingApproveToUserTransfers)                               // 团队待审批对其他个人转账页面
	// 团队(out)转出审批
	mux.HandleFunc("/v1/tea/team/transfer/approve/team_to_team", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.ApproveTeaTeamToTeamTransferAPI))                // 审批团队对团队转账API
	mux.HandleFunc("/v1/tea/team/transfer/approve/team_to_user", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.ApproveTeaTeamToUserTransferAPI))                // 审批团队对用户转账API
	mux.HandleFunc("/v1/tea/team/transfer/reject_approval/team_to_team", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.RejectTeaTeamToTeamTransferApprovalAPI)) // 拒绝审批团队对团队转账API
	mux.HandleFunc("/v1/tea/team/transfer/reject_approval/team_to_user", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.RejectTeaTeamToUserTransferApprovalAPI)) // 拒绝审批团队对用户转账API
	// 团队(out)转出成功记录
	mux.HandleFunc("/v1/tea/team/transfers/team_to_team/completed/page", route.GetTeaTeamToTeamCompletedTransfers) // 团队对团队转账已完成状态页面
	mux.HandleFunc("/v1/tea/team/transfers/team_to_user/completed/page", route.GetTeaTeamToUserCompletedTransfers) // 团队对个人转账已完成状态页面
	// 团队(out)转出未达成记录
	mux.HandleFunc("/v1/tea/team/transfers/team_to_team/Outstanding/page", route.GetTeaTeamToTeamOutstandingTransfers) // 团队对团队转账未达成页面（包含不批准、待接收、被拒绝、超时）
	mux.HandleFunc("/v1/tea/team/transfers/team_to_user/Outstanding/page", route.GetTeaTeamToUserOutstandingTransfers) // 团队对个人转账未达成页面（包含不批准、待接收、被拒绝、超时）
	// 团队(in)转入待确认(包含已超时)
	mux.HandleFunc("/v1/tea/team/transfers/team_from_team/pending/page", route.GetTeaTeamPendingFromTeamTransfers) // 团队待确认来自其他团队转入转账页面
	mux.HandleFunc("/v1/tea/team/transfers/team_from_user/pending/page", route.GetTeaTeamPendingFromUserTransfers) // 团队待确认来自其他个人转入转账页面
	// 团队(in)对来自其他团队或者个人转入的（确认/拒绝）操作
	mux.HandleFunc("/v1/tea/team/transfer/confirm/team_from_user", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.ConfirmTeaTeamFromUserTransferAPI)) // 团队确认接收来自个人转账API
	mux.HandleFunc("/v1/tea/team/transfer/reject/team_from_user", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.RejectTeaTeamFromUserTransferAPI))   // 团队拒绝接收来自个人转账API
	mux.HandleFunc("/v1/tea/team/transfer/confirm/team_from_team", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.ConfirmTeaTeamFromTeamTransferAPI)) // 团队确认接收来自团队转账API
	mux.HandleFunc("/v1/tea/team/transfer/reject/team_from_team", route.RequireAgentScopeAPI(dao.AgentScopeTrade, route.RejectTeaTeamFromTeamTransferAPI))   // 团队拒绝接收来自团队转账API
	// 团队(in)转入成功记录
	mux.HandleFunc("/v1/tea/team/transfers/team_from_team/completed/page", route.GetTeaTeamFromTeamCompletedTransfers) // 团队接收团队转入已完成记录页面
	mux.HandleFunc("/v1/tea/team/transfers/team_from_user/completed/page", route.GetTeaTeamFromUserCompletedTransfers) // 团队接收用户转入已完成记录页面
	// 团队(in)转入已拒绝记录
	mux.HandleFunc("/v1/tea/team/transfers/team_from_team/rejected/page", route.GetTeaTeamFromTeamRejectedTransfers) // 团队接收团队已拒绝记录页面
	mux.HandleFunc("/v1/tea/team/transfers/team_from_user/rejected/page", route.GetTeaTeamFromUserRejectedTransfers) // 团队接收用户已拒绝记录页面
	// 团队(in)转入已超时记录
	mux.HandleFunc("/v1/tea/team/transfers/team_from_team/expired/page", route.GetTeaTeamFromTeamExpiredTransfers) // 团队接收团队转入已超时记录页面
	mux.HandleFunc("/v1/tea/team/transfers/team_from_user/expired/page", route.GetTeaTeamFromUserExpiredTransfers) // 团队接收用户转入已超时记录页面
	// TODO:团队查询特定转账记录
	//mux.HandleFunc("/v1/tea/team/transactions/page", route.HandleTeaTeamTransactionHistory) // 团队交易流水页面路由
	//mux.HandleFunc("/v1/tea/team/operations/history/page", route.HandleTeaTeamOperationsHistory) // 团队操作历史页面路由

	// define in help.go 帮助 文档 信息
	mux.HandleFunc("/v1/help/faq", route.FAQ)
	mux.HandleFunc("/v1/help/doc", route.Doc)
	// about
	mux.HandleFunc("/v1/about", route.About)

	// 创建服务器
	server := &http.Server{
		Addr:           util.Config.Address,
		Handler:        mux,
		ReadTimeout:    time.Duration(util.Config.ReadTimeout) * time.Second, // 修正时间单位
		WriteTimeout:   time.Duration(util.Config.WriteTimeout) * time.Second,
		MaxHeaderBytes: 1 << 20,
	}
	// 启动定时处理过期转账的任务,测试时不作检查
	// go func() {
	// 	ticker := time.NewTicker(30 * time.Minute) // 每30分钟检查一次
	// 	defer ticker.Stop()

	// 	for range ticker.C {
	// 		log.Println("开始处理过期转账...start processing expired transfers...")
	// 		if err := route.ProcessExpiredTransfersJob(); err != nil {
	// 			log.Printf("处理过期转账失败, start processing expired transfers: %v", err)
	// 		} else {
	// 			log.Println("过期转账处理完成, expired transfer has been processed")
	// 		}
	// 	}
	// }()

	// 监听系统退出信号，优雅关闭
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-quit
		log.Println("received shutdown signal, stopping the teachat server...")

		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		if err := server.Shutdown(ctx); err != nil {
			log.Printf("teachat app was forcibly shut down: %v", err)
			return
		}
		log.Println("teachat app has been gracefully stopped")
	}()

	// 启动服务器
	log.Printf("teachat %s server started, listening on address: %s", util.Version(), util.Config.Address)
	log.Println("星际茶棚，开门迎客 Interstellar Tea House, open for business")
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Printf("teachat server failed to start: %v", err)
		return
	}

	<-shutdownDone

}
