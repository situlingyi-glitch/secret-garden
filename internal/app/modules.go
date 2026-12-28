// Package app 负责依赖组装（DI）：把配置、基础设施与 12 个模块装配成可运行的进程。
// 集中在此处创建，避免各模块自行 new 依赖导致边界失控。
package app

import (
	"github.com/jackc/pgx/v5/pgxpool"

	admin "github.com/secret-garden/secret-garden/internal/modules/admin"
	adminapi "github.com/secret-garden/secret-garden/internal/modules/admin/api"
	ai "github.com/secret-garden/secret-garden/internal/modules/ai"
	aiapi "github.com/secret-garden/secret-garden/internal/modules/ai/api"
	commerce "github.com/secret-garden/secret-garden/internal/modules/commerce"
	commerceapi "github.com/secret-garden/secret-garden/internal/modules/commerce/api"
	community "github.com/secret-garden/secret-garden/internal/modules/community"
	communityapi "github.com/secret-garden/secret-garden/internal/modules/community/api"
	content "github.com/secret-garden/secret-garden/internal/modules/content"
	contentapi "github.com/secret-garden/secret-garden/internal/modules/content/api"
	identity "github.com/secret-garden/secret-garden/internal/modules/identity"
	identityapi "github.com/secret-garden/secret-garden/internal/modules/identity/api"
	ledger "github.com/secret-garden/secret-garden/internal/modules/ledger"
	ledgerapi "github.com/secret-garden/secret-garden/internal/modules/ledger/api"
	messaging "github.com/secret-garden/secret-garden/internal/modules/messaging"
	messagingapi "github.com/secret-garden/secret-garden/internal/modules/messaging/api"
	moderation "github.com/secret-garden/secret-garden/internal/modules/moderation"
	moderationapi "github.com/secret-garden/secret-garden/internal/modules/moderation/api"
	platformmod "github.com/secret-garden/secret-garden/internal/modules/platform"
	platformapi "github.com/secret-garden/secret-garden/internal/modules/platform/api"
	playback "github.com/secret-garden/secret-garden/internal/modules/playback"
	playbackapi "github.com/secret-garden/secret-garden/internal/modules/playback/api"
	region "github.com/secret-garden/secret-garden/internal/modules/region"
	regionapi "github.com/secret-garden/secret-garden/internal/modules/region/api"
)

// Modules 持有 12 个模块对外暴露的接口实例。
// 进程内只允许通过这里的接口互相调用，禁止跨模块读表。
type Modules struct {
	Identity   identityapi.Service
	Region     regionapi.Service
	Content    contentapi.Service
	Playback   playbackapi.Service
	Commerce   commerceapi.Service
	Ledger     ledgerapi.Service
	AI         aiapi.Service
	Community  communityapi.Service
	Messaging  messagingapi.Service
	Moderation moderationapi.Service
	Admin      adminapi.Service
	Platform   platformapi.Service
}

// Dependencies 是模块装配所需的基础设施。
type Dependencies struct {
	DB          *pgxpool.Pool
	TokenSecret string // playToken 与试算令牌的 HS256 密钥
}

// NewModules 构造全部模块。账本与播放模块已接入真实依赖，其余仍为骨架实现。
func NewModules(deps Dependencies) Modules {
	playbackSvc := playback.New(playback.Config{
		Pool:   deps.DB,
		Secret: deps.TokenSecret,
	})
	return Modules{
		Identity: identity.New(),
		Region:   region.New(),
		Content:  content.New(),
		Playback: playbackSvc,
		Commerce: commerce.New(),
		Ledger: ledger.New(ledger.Config{
			Pool:        deps.DB,
			Playback:    playbackSvc,
			QuoteSecret: deps.TokenSecret,
		}),
		AI:         ai.New(),
		Community:  community.New(),
		Messaging:  messaging.New(),
		Moderation: moderation.New(),
		Admin:      admin.New(),
		Platform:   platformmod.New(),
	}
}
