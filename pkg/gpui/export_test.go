package gpui

import "reflect"

// OwnTextColor returns the color that was set on the element itself.
func (d *DivElement) OwnTextColor() Color { return d.style.text.color }

// Listeners returns the length of the table of an entity's subscriptions.
func Listeners[T any](e Entity[T]) int { return len(e.box.listeners.subs) }

// Owned returns how many subscriptions an entity keeps.
func Owned[T any](e Entity[T]) int { return len(e.box.owned) }

// GlobalListeners returns the length of the table of a global's subscriptions.
func GlobalListeners[G any](a *App) int { return len(a.global(reflect.TypeFor[G]()).listeners.subs) }

// IconCount returns how many drawings the application remembers.
func IconCount(a *App) int { return len(a.assets.icons.icons) + len(a.assets.data.icons) }

// SetPictureBudget changes the memory for the textures of pictures.
func SetPictureBudget(a *App, bytes int) { a.pictures.budget = bytes }

// PictureBytes returns the size of all textures of pictures.
func PictureBytes(a *App) int { return a.pictures.bytes }

// PictureCount returns how many files a window knows.
func PictureCount(w *Window) int { return len(w.pictures.known) }
