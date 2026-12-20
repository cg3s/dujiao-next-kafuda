package contract

import "regexp"

var imagePath = regexp.MustCompile(`^/uploads/([\pL\pN_-]+/)*[\pL\pN_-]+(\.[\pL\pN_-]+)*\.(?i:png|jpe?g|gif|webp)$`)

// IsImagePath checks the public path of a locally uploaded raster image.
func IsImagePath(path string) bool {
	return imagePath.MatchString(path)
}
