package activity

import "errors"

// UserError はユーザ起因の検証失敗。Validate が返す error のうち *UserError だけが
// ユーザ起因で、呼び出し側は Msg を gamelog へ出して操作を取り消す。それ以外の error は致命的
type UserError struct{ Msg string }

// Error は error インターフェースを満たす
func (e *UserError) Error() string { return e.Msg }

// アクティビティ関連のエラー定数
var (
	ErrActivityNil           = errors.New("activity is nil")
	ErrBehaviorUnregistered  = errors.New("unregistered behavior")
	ErrActorNotSet           = errors.New("actor is not set")
	ErrActivityNotFound      = errors.New("activity not found")
	ErrActivityActorNotFound = errors.New("activity actor not found")
	ErrActivityCannotPause   = errors.New("activity cannot be paused")
	ErrActivityCannotResume  = errors.New("activity cannot be resumed")
	ErrUnsupportedActivity   = errors.New("unsupported activity type")

	// ErrParamsTypeMismatch は Params の型がアクティビティと合わないことを示す。構築ミスのシステムエラー
	ErrParamsTypeMismatch = errors.New("activity params type mismatch")

	// errNoAmmo は口径の合う弾薬を持っていないことを示す
	errNoAmmo = errors.New("no ammo")
	// errNotEnoughAmmoToSwap は別の弾種しか無く、入れ替えると装弾数が減ることを示す
	errNotEnoughAmmoToSwap = errors.New("not enough ammo to swap")

	// errItemNoEffect はアイテムが行動の組の効果を持たないことを示す。タブの判定と食い違う構築ミスのシステムエラー
	errItemNoEffect = errors.New("item has no effect")

	// ErrPlaceCountInvalid は置く個数が1未満であることを示す。構築ミスのシステムエラー
	ErrPlaceCountInvalid = errors.New("place count is less than 1")

	ErrAttackTargetInvalid = errors.New("attack target is invalid")
	ErrAttackerDead        = errors.New("attacker is dead")
	ErrTargetNoHPComponent = errors.New("target has no HP component")
	ErrNoAttackSource      = errors.New("no valid attack source")

	ErrShootNoFireWeapon = errors.New("no ranged weapon equipped")

	errTargetNotVehicle = errors.New("target is not a vehicle")

	errThrowItemNotInBackpack = errors.New("thrown item is not in the actor's backpack")
	errThrowTooHeavy          = errors.New("item is too heavy to throw")
	errThrowTargetInvalid     = errors.New("throw target is invalid")
	errThrowOutOfRange        = errors.New("throw target is out of range")
	errThrowLineBlocked       = errors.New("throw line is blocked")

	// errDoorTargetNotAlive と errDoorTargetNotDoor は扉の開け閉めの対象が不正なことを示す。対象の選択は生きた扉だけを選ぶので、起きれば呼び出し側の不変条件違反
	errDoorTargetNotAlive = errors.New("target is not alive")
	errDoorTargetNotDoor  = errors.New("target is not a door")

	ErrMoveTargetInvalid   = errors.New("move destination is invalid")
	ErrGridElementNotFound = errors.New("GridElement component not found")

	ErrNoItemsToPickup  = errors.New("no items to pick up")
	ErrItemPickupFailed = errors.New("failed to pick up item")

	ErrTalkNoDialog     = errors.New("talk target has no dialog")
	ErrTalkTargetNoName = errors.New("talk target has no name")

	ErrRestInvalidDuration = errors.New("rest duration is invalid")

	ErrWaitInvalidDuration = errors.New("wait duration is invalid")

	ErrReadNeedsBook         = errors.New("reading requires a book")
	ErrReadTargetInvalid     = errors.New("read target is invalid")
	ErrReadTargetNotItem     = errors.New("read target is not an item")
	ErrReadBookNotInBackpack = errors.New("book is not in the backpack")

	ErrCraftNeedsRecipe      = errors.New("crafting requires a recipe")
	ErrCraftTargetInvalid    = errors.New("craft target is invalid")
	ErrCraftTargetNotRecipe  = errors.New("craft target is not a recipe")
	ErrCraftRecipeNameGet    = errors.New("cannot get recipe name")
	ErrCraftMaterialShortage = errors.New("required materials or tools are insufficient")
	ErrCraftEntityNotSet     = errors.New("crafting entity is not set")

	ErrWarpHoleNotFound = errors.New("warp hole not found")
	ErrWarpUnknownType  = errors.New("unknown warp type")
	ErrWarpNoHole       = errors.New("no warp hole")
)
