package lifecycle

import (
	"errors"
	"fmt"

	gc "github.com/kijimaD/ruins/internal/components"
	w "github.com/kijimaD/ruins/internal/world"
	"github.com/mlange-42/ark/ecs"
)

// errStateChangeAlreadyRequested はステート遷移リクエストが既にあるときに返す
var errStateChangeAlreadyRequested = errors.New("request is already set")

// RequestStateChange はステート遷移イベントエンティティを作成する。既にイベントが存在する場合はエラーを返す
func RequestStateChange(world w.World, event gc.StateChangeRequest) error {
	var existing *gc.StateChangeRequest
	existingQuery := ecs.NewFilter1[gc.StateChangeRequest](world.ECS).Query()
	for existingQuery.Next() {
		entity := existingQuery.Entity()
		existing = world.Components.StateChangeRequest.Get(entity)
	}
	if existing != nil {
		return fmt.Errorf("%w: tried to set %T → %T",
			errStateChangeAlreadyRequested, existing.Payload, event.Payload)
	}
	entity := world.ECS.NewEntity()
	world.Components.StateChangeRequest.Add(entity, &event)
	return nil
}

// HasStateChangeRequest はまだ処理されていないステート遷移リクエストがあるかを返す
func HasStateChangeRequest(world w.World) bool {
	q := ecs.NewFilter1[gc.StateChangeRequest](world.ECS).Query()
	found := q.Count() > 0
	q.Close()
	return found
}

// ConsumeStateChange はステート遷移イベントを読み取り、エンティティを削除する。
// イベントが無い場合は nil を返す
func ConsumeStateChange(world w.World) *gc.StateChangeRequest {
	var event *gc.StateChangeRequest
	var eventEntity ecs.Entity
	eventQuery := ecs.NewFilter1[gc.StateChangeRequest](world.ECS).Query()
	for eventQuery.Next() {
		entity := eventQuery.Entity()
		// Getはストレージへのポインタを返し、RemoveEntityで失効するため値をコピーする
		copied := *world.Components.StateChangeRequest.Get(entity)
		event = &copied
		eventEntity = entity
	}
	if event == nil {
		return nil
	}
	world.ECS.RemoveEntity(eventEntity)
	return event
}
