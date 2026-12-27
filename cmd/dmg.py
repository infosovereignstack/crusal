"""Finder layout for the read-only installer."""
files = ["build/Crusal.app"]
symlinks = {"Applications": "/Applications"}
icon = "build/Crusal.app/Contents/Resources/Crusal.icns"
background = "builtin-arrow"
window_rect = ((180, 160), (640, 240))
icon_locations = {"Crusal.app": (146, 108), "Applications": (494, 108)}
icon_size = 106
text_size = 14
format = "UDZO"
