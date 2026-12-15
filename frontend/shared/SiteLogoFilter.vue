<template>
  <!-- Keep the filter in the document so both apps can reference it at any deployment path. -->
  <svg width="0" height="0" aria-hidden="true" focusable="false" style="position: absolute">
    <defs>
      <filter id="site-logo-ink" color-interpolation-filters="sRGB">
        <!-- White overlay, opaque for near-black ink and transparent for brighter colors. -->
        <feColorMatrix
          in="SourceGraphic"
          type="matrix"
          values="0 0 0 0 1
                  0 0 0 0 1
                  0 0 0 0 1
                  -1.4 -1.4 -1.4 0 1.6"
        />
        <feComposite in2="SourceGraphic" operator="atop" />
      </filter>
    </defs>
  </svg>
</template>

<style>
.dark .site-logo-adaptive,
.site-logo-dark-surface .site-logo-adaptive {
  filter: url(#site-logo-ink);
}
</style>
