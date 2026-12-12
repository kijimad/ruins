package systems

import (
	w "github.com/kijimaD/ruins/internal/world"
)

// InitializeSystems は全システムを初期化して Updaters と Renderers のマップを返す
func InitializeSystems(world w.World) (map[string]w.Updater, map[string]w.Renderer) {
	updaters := make(map[string]w.Updater)
	renderers := make(map[string]w.Renderer)

	// Updaters（ロジック更新システム） ================
	cameraSystem := &CameraSystem{}
	updaters[cameraSystem.String()] = cameraSystem

	animationSystem := NewAnimationSystem()
	updaters[animationSystem.String()] = animationSystem

	turnSystem := &TurnSystem{}
	updaters[turnSystem.String()] = turnSystem

	deadCleanupSystem := &DeadCleanupSystem{}
	updaters[deadCleanupSystem.String()] = deadCleanupSystem

	debugInvincibleSystem := &DebugInvincibleSystem{}
	updaters[debugInvincibleSystem.String()] = debugInvincibleSystem

	autoInteractionSystem := &AutoInteractionSystem{}
	updaters[autoInteractionSystem.String()] = autoInteractionSystem

	statsChangedSystem := &StatsChangedSystem{}
	updaters[statsChangedSystem.String()] = statsChangedSystem

	inventoryChangedSystem := &WeightDirtySystem{}
	updaters[inventoryChangedSystem.String()] = inventoryChangedSystem

	weatherSystem := &WeatherSystem{}
	updaters[weatherSystem.String()] = weatherSystem

	areaEntrySystem := &AreaEntrySystem{}
	updaters[areaEntrySystem.String()] = areaEntrySystem

	wetnessSystem := &WetnessSystem{}
	updaters[wetnessSystem.String()] = wetnessSystem

	temperatureSystem := &TemperatureSystem{}
	updaters[temperatureSystem.String()] = temperatureSystem

	perishSystem := &PerishSystem{}
	updaters[perishSystem.String()] = perishSystem

	healthRegenSystem := &HealthRegenSystem{}
	updaters[healthRegenSystem.String()] = healthRegenSystem

	conditionSystem := &ConditionSystem{}
	updaters[conditionSystem.String()] = conditionSystem

	fireSystem := &FireSystem{}
	updaters[fireSystem.String()] = fireSystem

	whileOnChargeSystem := &WhileOnChargeSystem{}
	updaters[whileOnChargeSystem.String()] = whileOnChargeSystem

	facilityFuelSystem := &FacilityFuelSystem{}
	updaters[facilityFuelSystem.String()] = facilityFuelSystem

	cubeControlsSystem := &CubeControlsSystem{}
	updaters[cubeControlsSystem.String()] = cubeControlsSystem

	deployedFuelSystem := &DeployedFuelSystem{}
	updaters[deployedFuelSystem.String()] = deployedFuelSystem

	enemySpawnerSystem := &EnemySpawnerSystem{}
	updaters[enemySpawnerSystem.String()] = enemySpawnerSystem

	raidSystem := &RaidSystem{}
	updaters[raidSystem.String()] = raidSystem

	visionSystem := NewVisionSystem()
	updaters[visionSystem.String()] = visionSystem

	// Renderers（描画システム） ================
	renderSpriteSystem := NewRenderSpriteSystem()
	renderers[renderSpriteSystem.String()] = renderSpriteSystem

	weatherScreenSystem := &WeatherScreenSystem{}
	renderers[weatherScreenSystem.String()] = weatherScreenSystem

	// HUDRenderingSystem は Updater と Renderer の両方を実装
	hudRenderingSystem := NewHUDRenderingSystem(world)
	updaters[hudRenderingSystem.String()] = hudRenderingSystem
	renderers[hudRenderingSystem.String()] = hudRenderingSystem

	// VisualEffectSystem は Updater と Renderer の両方を実装
	visualEffectSystem := &VisualEffectSystem{}
	updaters[visualEffectSystem.String()] = visualEffectSystem
	renderers[visualEffectSystem.String()] = visualEffectSystem

	return updaters, renderers
}
