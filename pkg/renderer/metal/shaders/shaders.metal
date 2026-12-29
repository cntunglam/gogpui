// Copyright 2022 - 2025 Zed Industries, Inc.
// Licensed under the Apache License, Version 2.0.
// Quad, shadow, underline, and sprite shading translated from GPUI's shaders.metal and changed:
// premultiplied RGBA colors and this library's primitive layouts.

#include <metal_stdlib>
using namespace metal;

// Layouts match pkg/scene. Colors are premultiplied RGBA, rectangles x, y, w, h.

struct Background {
  uint kind;
  uint color_space;
  float angle;
  uint _pad0;
  float2 params;
  uint2 _pad1;
  float4 color0;
  float4 color1;
};

struct Quad {
  uint order;
  uint border_style;
  uint2 _pad0;
  float4 bounds;
  float4 content_mask;
  Background background;
  float4 border_color;
  float4 corner_radii;   // top left, top right, bottom right, bottom left
  float4 border_widths;  // top, right, bottom, left
};

struct Shadow {
  uint order;
  float blur_radius;
  uint inset;
  uint _pad0;
  float4 bounds;
  float4 content_mask;
  float4 corner_radii;
  float4 shape_bounds;
  float4 shape_corner_radii;
  float4 color;
};

struct Path {
  uint order;
  uint _pad0[3];
  float4 bounds;
  float4 content_mask;
  float4 atlas_bounds;
  Background background;
  float4 fill_bounds;
};

struct Underline {
  uint order;
  float thickness;
  uint wavy;
  uint _pad0;
  float4 bounds;
  float4 content_mask;
  float4 color;
};

struct PolychromeSprite {
  uint order;
  float opacity;
  uint texture;
  uint _pad0;
  float4 bounds;
  float4 content_mask;
  float4 atlas_bounds;
  float4 corner_radii;
};

struct MonochromeSprite {
  uint order;
  uint _pad0[3];
  float4 bounds;
  float4 content_mask;
  float4 atlas_bounds;
  float4 color;
  float4 transform;  // 2x2 matrix, column-major, about the center of bounds
  float2 translation;
  uint2 _pad1;
};

struct NativeView {
  uint order;
  uint _pad0;
  ulong id;
  float4 bounds;
  float4 content_mask;
  float4 background;
};

struct ViewportUniforms {
  float2 viewport_size;
  float2 monochrome_atlas_size;
  float2 polychrome_atlas_size;
  float2 _pad0;
};

static float4 device_position(float2 p, constant ViewportUniforms &view) {
  return float4(p / view.viewport_size * float2(2, -2) + float2(-1, 1), 0, 1);
}

// Corner of a triangle strip covering the part of rect inside mask.
static float4 clipped_corner(uint vertex_id, float4 rect, float4 mask,
                             constant ViewportUniforms &view) {
  float2 lo = max(rect.xy, mask.xy);
  float2 hi = max(lo, min(rect.xy + rect.zw, mask.xy + mask.zw));
  return device_position(mix(lo, hi, float2(vertex_id & 1u, vertex_id >> 1u)), view);
}

static float pick_corner(float2 center_to_point, float4 v) {
  if (center_to_point.x < 0) {
    return center_to_point.y < 0 ? v.x : v.w;
  }
  return center_to_point.y < 0 ? v.y : v.z;
}

static float corner_sdf(float2 corner_center_to_point, float radius) {
  if (radius == 0) {
    return max(corner_center_to_point.x, corner_center_to_point.y);
  }
  return length(max(float2(0), corner_center_to_point)) +
         min(0.0, max(corner_center_to_point.x, corner_center_to_point.y)) - radius;
}

static float rect_sdf(float2 point, float4 rect, float4 radii) {
  float2 half_size = rect.zw / 2;
  float2 center_to_point = point - rect.xy - half_size;
  float radius = pick_corner(center_to_point, radii);
  return corner_sdf(abs(center_to_point) - half_size + radius, radius);
}

// Approximate signed distance to an ellipse, for points in its positive quadrant.
static float quarter_ellipse_sdf(float2 point, float2 radii) {
  float2 circle_vec = point / radii;
  float unit_circle_sdf = length(circle_vec) - 1.0;
  return unit_circle_sdf * (radii.x + radii.y) * -0.5;
}

static float4 premultiplied_oklab(float4 color) {
  if (color.a <= 0) {
    return float4(0);
  }
  float3 rgb = pow(color.rgb / color.a, float3(2.2));
  float3 lms = float3(dot(rgb, float3(0.4122214708, 0.5363325363, 0.0514459929)),
                      dot(rgb, float3(0.2119034982, 0.6806995451, 0.1073969566)),
                      dot(rgb, float3(0.0883024619, 0.2817188376, 0.6299787005)));
  lms = pow(lms, float3(1.0 / 3.0));
  return float4(dot(lms, float3(0.2104542553, 0.7936177850, -0.0040720468)),
                dot(lms, float3(1.9779984951, -2.4285922050, 0.4505937099)),
                dot(lms, float3(0.0259040371, 0.7827717662, -0.8086757660)), 1) * color.a;
}

static float4 premultiplied_srgb(float4 lab) {
  if (lab.a <= 0) {
    return float4(0);
  }
  float3 c = lab.rgb / lab.a;
  float3 lms = float3(c.x + 0.3963377774 * c.y + 0.2158037573 * c.z,
                      c.x - 0.1055613458 * c.y - 0.0638541728 * c.z,
                      c.x - 0.0894841775 * c.y - 1.2914855480 * c.z);
  lms = lms * lms * lms;
  float3 rgb = float3(dot(lms, float3(4.0767416621, -3.3077115913, 0.2309699292)),
                      dot(lms, float3(-1.2684380046, 2.6097574011, -0.3413193965)),
                      dot(lms, float3(-0.0041960863, -0.7034186147, 1.7076147010)));
  return float4(pow(saturate(rgb), float3(1.0 / 2.2)), 1) * lab.a;
}

// Ordered 4x4 dithering, between -1 and 1.
static float dither_offset(float2 position) {
  uint2 cell = uint2(position) & 3u;
  uint z = cell.x ^ cell.y;
  uint threshold = ((z & 1u) << 3) | ((cell.y & 1u) << 2) | (z & 2u) | ((cell.y & 2u) >> 1);
  return (float(threshold) + 0.5) / 8 - 1;
}

static float4 gradient_color(constant Background &background, float4 rect, float2 position) {
  float angle = (fmod(background.angle, 360.0) - 90) * (M_PI_F / 180);
  float2 direction = float2(cos(angle), sin(angle));
  // Diagonals follow the shape's proportions.
  if (rect.z > rect.w) {
    direction.y *= rect.w / rect.z;
  } else {
    direction.x *= rect.z / rect.w;
  }
  float extent = abs(direction.x) > abs(direction.y) ? rect.z : rect.w;
  float along = dot(position - rect.xy - rect.zw / 2, direction) / (length(direction) * extent) + 0.5;
  float start = background.params.x, span = background.params.y - start;
  float t = span == 0 ? step(start, along) : saturate((along - start) / span);

  float4 color;
  if (background.color_space == 1) {
    color = premultiplied_srgb(mix(premultiplied_oklab(background.color0),
                                   premultiplied_oklab(background.color1), t));
  } else {
    color = mix(background.color0, background.color1, t);
  }
  // Dithering hides bands of equal color.
  color.rgb = clamp(color.rgb + dither_offset(position) / 255, 0, color.a);
  return color;
}

static float4 background_color(constant Background &background, float4 rect, float2 position) {
  switch (background.kind) {
    case 1:
      return gradient_color(background, rect, position);
    case 2: {
      float width = background.params.x, height = width + background.params.y;
      float across = M_SQRT1_2_F;  // from vertical distance to distance across a line
      float period = height * across;
      float offset = fmod(dot(position - rect.xy, float2(across)), period);
      float distance = min(offset, period - offset) - width * across / 2;
      return background.color0 * saturate(0.5 - distance);
    }
    case 3: {
      float2 cell = floor((position - rect.xy) / background.params.x);
      return background.color0 * saturate(fmod(cell.x + cell.y, 2));
    }
    default:
      return background.color0;
  }
}

// Dashes are twice as long as the border is wide, with gaps of one width. Their
// position is measured in periods of a dash and a gap; a velocity is the number
// of periods per pixel.
constant float DASH_LENGTH = 2.0 / 3.0;

static float dash_velocity(float border_width) { return border_width <= 0 ? 0 : 1 / (3 * border_width); }

// Corners take the larger dashes of their two sides.
static float corner_velocity(float a, float b) {
  return a == 0 ? b : b == 0 ? a : min(a, b);
}

static float dash_alpha(float t, float period, float velocity) {
  float centered = fmod(t + period / 2 - DASH_LENGTH / 2, period) - period / 2;
  return saturate(0.5 - (abs(centered) - DASH_LENGTH / 2) / velocity);
}

// Coverage of a dashed border at a point. Each side of a rectangle starts and ends
// with a dash; with rounded corners the dashes run around the whole perimeter.
static float dashed_border(constant Quad &quad, float2 point, float2 center_to_point,
                           float2 corner_center_to_point, float radius) {
  float2 size = quad.bounds.zw;
  float4 r = quad.corner_radii, w = quad.border_widths;
  bool horizontal = corner_center_to_point.x < corner_center_to_point.y;
  float t, total, velocity;
  if (all(r == 0)) {
    float2 width = float2(max(w.x, w.z), max(w.y, w.w));
    horizontal = width.y == 0 || (width.x != 0 && horizontal);
    velocity = dash_velocity(horizontal ? width.x : width.y);
    t = (horizontal ? point.x : point.y) * velocity;
    total = (horizontal ? size.x : size.y) * velocity - DASH_LENGTH;
    if (total < 1) {
      return total > DASH_LENGTH ? dash_alpha(t, total, velocity) : 1;
    }
  } else {
    float top = dash_velocity(w.x), right = dash_velocity(w.y);
    float bottom = dash_velocity(w.z), left = dash_velocity(w.w);
    float4 corner = float4(corner_velocity(top, left), corner_velocity(top, right),
                           corner_velocity(bottom, right), corner_velocity(bottom, left));
    float4 arc = r * M_PI_2_F * corner;
    // Where each part begins, clockwise from the end of the top left corner.
    float top_right = (size.x - r.x - r.y) * top;
    float right_side = top_right + arc.y;
    float bottom_right = right_side + (size.y - r.y - r.z) * right;
    float bottom_side = bottom_right + arc.z;
    float bottom_left = bottom_side + (size.x - r.z - r.w) * bottom;
    float left_side = bottom_left + arc.w;
    float top_left = left_side + (size.y - r.w - r.x) * left;
    total = top_left + arc.x;
    if (all(corner_center_to_point >= 0)) {
      float along = atan2(corner_center_to_point.y, corner_center_to_point.x) * radius;
      if (center_to_point.x >= 0) {
        velocity = center_to_point.y < 0 ? corner.y : corner.z;
        t = center_to_point.y < 0 ? right_side - along * velocity : bottom_right + along * velocity;
      } else {
        velocity = center_to_point.y < 0 ? corner.x : corner.w;
        t = center_to_point.y < 0 ? top_left + along * velocity : left_side - along * velocity;
      }
    } else if (horizontal) {
      velocity = center_to_point.y < 0 ? top : bottom;
      t = center_to_point.y < 0 ? (point.x - r.x) * top : bottom_left - (point.x - r.w) * bottom;
    } else {
      velocity = center_to_point.x < 0 ? left : right;
      t = center_to_point.x < 0 ? top_left - (point.y - r.x) * left : right_side + (point.y - r.y) * right;
    }
    if (total < 1) {
      return 1;
    }
  }
  return dash_alpha(t, total / floor(total), velocity);
}

struct QuadVarying {
  float4 position [[position]];
  uint id [[flat]];
};

vertex QuadVarying quad_vertex(uint vertex_id [[vertex_id]], uint id [[instance_id]],
                               constant Quad *quads [[buffer(0)]],
                               constant ViewportUniforms &view [[buffer(1)]]) {
  return {clipped_corner(vertex_id, quads[id].bounds, quads[id].content_mask, view), id};
}

fragment float4 quad_fragment(QuadVarying in [[stage_in]],
                              constant Quad *quads [[buffer(0)]]) {
  constant Quad &quad = quads[in.id];
  float4 background = background_color(quad.background, quad.bounds, in.position.xy);

  const float threshold = 0.5;  // from a pixel's center to its edge
  float2 half_size = quad.bounds.zw / 2;
  float2 center_to_point = in.position.xy - quad.bounds.xy - half_size;
  float radius = pick_corner(center_to_point, quad.corner_radii);
  float2 border = float2(center_to_point.x < 0 ? quad.border_widths.w : quad.border_widths.y,
                         center_to_point.y < 0 ? quad.border_widths.x : quad.border_widths.z);
  // Missing borders move outside the quad so they leave no antialiased edge.
  float2 inner_border = float2(border.x == 0 ? -threshold : border.x,
                               border.y == 0 ? -threshold : border.y);

  // Everything below is mirrored into the bottom right quadrant.
  float2 corner_to_point = abs(center_to_point) - half_size;
  float2 corner_center_to_point = corner_to_point + radius;
  float2 inner_corner_to_point = corner_to_point + inner_border;
  bool near_rounded_corner = all(corner_center_to_point >= 0);
  if (all(inner_corner_to_point < -threshold) && !near_rounded_corner) {
    return background;
  }

  float outer = corner_sdf(corner_center_to_point, radius);

  // Distance inside the border's inner edge: negative within the border.
  float inner;
  if (any(corner_center_to_point <= 0)) {
    inner = -max(inner_corner_to_point.x, inner_corner_to_point.y);
  } else if (any(inner_corner_to_point > 0)) {
    inner = -1;
  } else if (inner_border.x == inner_border.y) {
    inner = -(outer + inner_border.x);
  } else {
    inner = quarter_ellipse_sdf(corner_center_to_point, max(float2(0), radius - inner_border));
  }

  float4 color = background;
  if (max(inner, outer) < threshold) {
    float4 edge = quad.border_color * saturate(threshold - inner);
    if (quad.border_style == 1) {
      edge *= dashed_border(quad, in.position.xy - quad.bounds.xy, center_to_point,
                            corner_center_to_point, radius);
    }
    color = edge + background * (1 - edge.a);
  }
  return color * saturate(threshold - outer);
}

static float erf7(float x) {
  x = clamp(x, -10.0, 10.0) * (2.0 / sqrt(M_PI_F));
  float xx = x * x;
  x = x + (0.24295 + (0.03395 + 0.0104 * xx) * xx) * (x * xx);
  return x / sqrt(1.0 + x * x);
}

// Raph Levien's blurred rounded rectangle approximation:
// https://raphlinus.github.io/graphics/2020/04/21/blurred-rounded-rects.html
static float blurred_rect(float2 point, float4 rect, float4 radii, float sigma) {
  float2 size = rect.zw;
  float2 center_to_point = point - rect.xy - size / 2;
  float radius = pick_corner(center_to_point, radii);
  float s = max(sigma * sqrt(2.0), 1e-6);
  float s_inv = 1 / s;
  float min_edge = min(size.x, size.y);
  float r_max = 0.5 * min_edge;
  float r0 = min(sqrt(radius * radius + 1.15 * 1.15 * s * s), r_max);
  float r1 = min(sqrt(radius * radius + 4.0 * s * s), r_max);
  float exponent = 2 * r1 / r0;

  float2 extent = 0.5 * s_inv * size;
  float delta = 1.25 * s * (exp(-extent.x * extent.x) - exp(-extent.y * extent.y));
  float2 adjusted = float2(size.x + min(delta, 0.0), size.y - max(delta, 0.0));
  float scale = 0.5 * erf7(s_inv * 0.5 * (max(adjusted.x, adjusted.y) - 0.5 * radius));

  float2 p0 = abs(center_to_point) - (0.5 * adjusted - r1);
  float2 p1 = max(p0, 0.0);
  float outside = p1.x > 0 && p1.y > 0
      ? pow(pow(p1.x, exponent) + pow(p1.y, exponent), 1 / exponent)
      : p1.x + p1.y;
  float d = outside + min(max(p0.x, p0.y), 0.0) - r1;
  return scale * (erf7(s_inv * (min_edge + d)) - erf7(s_inv * d));
}

vertex QuadVarying shadow_vertex(uint vertex_id [[vertex_id]], uint id [[instance_id]],
                                 constant Shadow *shadows [[buffer(0)]],
                                 constant ViewportUniforms &view [[buffer(1)]]) {
  constant Shadow &shadow = shadows[id];
  float reach = 3 * shadow.blur_radius;
  float4 extent = shadow.inset != 0
      ? shadow.shape_bounds
      : float4(shadow.bounds.xy - reach, shadow.bounds.zw + 2 * reach);
  return {clipped_corner(vertex_id, extent, shadow.content_mask, view), id};
}

fragment float4 shadow_fragment(QuadVarying in [[stage_in]],
                                constant Shadow *shadows [[buffer(0)]]) {
  constant Shadow &shadow = shadows[in.id];
  float2 point = in.position.xy;
  float alpha = shadow.blur_radius == 0
      ? saturate(0.5 - rect_sdf(point, shadow.bounds, shadow.corner_radii))
      : blurred_rect(point, shadow.bounds, shadow.corner_radii, shadow.blur_radius);
  if (shadow.inset != 0) {
    alpha = (1 - alpha) *
            saturate(0.5 - rect_sdf(point, shadow.shape_bounds, shadow.shape_corner_radii));
  }
  return shadow.color * alpha;
}

vertex QuadVarying underline_vertex(uint vertex_id [[vertex_id]], uint id [[instance_id]],
                                    constant Underline *underlines [[buffer(0)]],
                                    constant ViewportUniforms &view [[buffer(1)]]) {
  return {clipped_corner(vertex_id, underlines[id].bounds, underlines[id].content_mask, view), id};
}

fragment float4 underline_fragment(QuadVarying in [[stage_in]],
                                   constant Underline *underlines [[buffer(0)]]) {
  constant Underline &line = underlines[in.id];
  if (line.wavy == 0) {
    return line.color;
  }
  // A sine wave around the middle of the bounds, in units of their height.
  float height = line.bounds.w;
  float2 point = (in.position.xy - line.bounds.xy) / height - float2(0, 0.5);
  float frequency = 2 * M_PI_F * line.thickness / height;
  float amplitude = 0.8 * line.thickness / height;
  float sine = sin(point.x * frequency) * amplitude;
  float slope = cos(point.x * frequency) * amplitude * frequency;
  float distance = abs(point.y - sine) / sqrt(1 + slope * slope) * height - line.thickness / 2;
  return line.color * saturate(0.5 - distance);
}

// The texture position of a pixel, kept off the neighbors of the sampled area.
static float2 texture_position(float2 position, float4 bounds, float4 area) {
  float2 p = area.xy + (position - bounds.xy) / bounds.zw * area.zw;
  return clamp(p, area.xy + 0.5, area.xy + area.zw - 0.5);
}

constexpr sampler texture_pixels(coord::pixel, filter::linear);

vertex QuadVarying polychrome_sprite_vertex(uint vertex_id [[vertex_id]], uint id [[instance_id]],
                                            constant PolychromeSprite *sprites [[buffer(0)]],
                                            constant ViewportUniforms &view [[buffer(1)]]) {
  return {clipped_corner(vertex_id, sprites[id].bounds, sprites[id].content_mask, view), id};
}

fragment float4 polychrome_sprite_fragment(QuadVarying in [[stage_in]],
                                           constant PolychromeSprite *sprites [[buffer(0)]],
                                           texture2d<float> texture [[texture(0)]]) {
  constant PolychromeSprite &sprite = sprites[in.id];
  float2 at = texture_position(in.position.xy, sprite.bounds, sprite.atlas_bounds);
  float distance = rect_sdf(in.position.xy, sprite.bounds, sprite.corner_radii);
  return texture.sample(texture_pixels, at) * sprite.opacity * saturate(0.5 - distance);
}

vertex QuadVarying path_vertex(uint vertex_id [[vertex_id]], uint id [[instance_id]],
                               constant Path *paths [[buffer(0)]],
                               constant ViewportUniforms &view [[buffer(1)]]) {
  return {clipped_corner(vertex_id, paths[id].bounds, paths[id].content_mask, view), id};
}

fragment float4 path_fragment(QuadVarying in [[stage_in]], constant Path *paths [[buffer(0)]],
                              texture2d<float> atlas [[texture(0)]]) {
  constant Path &path = paths[in.id];
  float2 at = texture_position(in.position.xy, path.bounds, path.atlas_bounds);
  return background_color(path.background, path.fill_bounds, in.position.xy) *
         atlas.sample(texture_pixels, at).r;
}

struct SpriteVarying {
  float4 position [[position]];
  float2 atlas_position;
  uint id [[flat]];
};

vertex SpriteVarying monochrome_sprite_vertex(uint vertex_id [[vertex_id]],
                                              uint id [[instance_id]],
                                              constant MonochromeSprite *sprites [[buffer(0)]],
                                              constant ViewportUniforms &view [[buffer(1)]]) {
  constant MonochromeSprite &sprite = sprites[id];
  float2 unit = float2(vertex_id & 1u, vertex_id >> 1u);
  float2x2 transform = float2x2(sprite.transform.xy, sprite.transform.zw);
  float2 center = sprite.bounds.xy + sprite.bounds.zw / 2;
  float2 p = center + transform * ((unit - 0.5) * sprite.bounds.zw) + sprite.translation;
  return {device_position(p, view), sprite.atlas_bounds.xy + unit * sprite.atlas_bounds.zw, id};
}

fragment float4 monochrome_sprite_fragment(SpriteVarying in [[stage_in]],
                                           constant MonochromeSprite *sprites [[buffer(0)]],
                                           texture2d<float> atlas [[texture(0)]]) {
  constexpr sampler pixels(coord::pixel, filter::linear);
  constant MonochromeSprite &sprite = sprites[in.id];
  float2 inside = in.position.xy - sprite.content_mask.xy;
  if (any(inside < 0) || any(inside >= sprite.content_mask.zw)) {
    return float4(0);
  }
  return sprite.color * atlas.sample(pixels, in.atlas_position).r;
}

vertex QuadVarying native_view_vertex(uint vertex_id [[vertex_id]], uint id [[instance_id]],
                                      constant NativeView *views [[buffer(0)]],
                                      constant ViewportUniforms &view [[buffer(1)]]) {
  return {clipped_corner(vertex_id, views[id].bounds, views[id].content_mask, view), id};
}

// This pipeline does not blend, so it erases what was drawn earlier.
fragment float4 native_view_fragment() {
  return float4(0);
}
