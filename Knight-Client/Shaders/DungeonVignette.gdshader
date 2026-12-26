shader_type canvas_item;

uniform vec4 vignette_color : source_color = vec4(0.02, 0.04, 0.07, 1.0);
uniform float intensity : hint_range(0.0, 1.0) = 0.36;
uniform float softness : hint_range(0.1, 1.2) = 0.58;
uniform vec4 danger_color : source_color = vec4(0.75, 0.08, 0.12, 1.0);
uniform float danger_pulse : hint_range(0.0, 1.0) = 0.0;

void fragment() {
	vec2 uv = UV * 2.0 - 1.0;
	float dist = length(uv * vec2(0.92, 1.04));
	float vig = smoothstep(1.0 - softness, 1.28, dist);
	float alpha = clamp(vig * (intensity + danger_pulse * 0.34), 0.0, 0.82);
	vec3 rgb = mix(vignette_color.rgb, danger_color.rgb, clamp(danger_pulse * 0.72, 0.0, 1.0));
	COLOR = vec4(rgb, alpha);
}
