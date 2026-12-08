"""
Blender 批处理脚本：合并 Source2Viewer-CLI 导出的 AK-47 + 弹匣 + 手臂 + 手套 GLB，
定格持枪 idle 姿态第 0 帧，压缩贴图并导出单个精简的预烘焙 ak47.glb。

用法：
  blender --background --python scripts/viewmodel/bake-ak47-glb.py -- ^
    --input .tmp/viewmodel-export/ak47 ^
    --output frontend/src/assets/models/ak47.glb ^
    --max-tex-size 1024
"""

import argparse
import os
import sys

try:
    import bpy
except ImportError:
    print(
        "[ERROR] 本脚本必须在 Blender 环境中运行。\n"
        "请先安装 Blender (https://www.blender.org/download/)，然后执行：\n"
        "  blender --background --python scripts/viewmodel/bake-ak47-glb.py -- "
        "--input .tmp/viewmodel-export/ak47 --output frontend/src/assets/models/ak47.glb"
    )
    sys.exit(1)


def parse_args():
    argv = sys.argv
    if "--" in argv:
        argv = argv[argv.index("--") + 1 :]
    else:
        argv = []
    parser = argparse.ArgumentParser(description="Bake CS2 AK-47 viewmodel GLBs into one static GLB")
    parser.add_argument("--input", required=True, help="Directory containing exported Source2Viewer GLB files")
    parser.add_argument("--output", required=True, help="Output path for single baked GLB")
    parser.add_argument("--max-tex-size", type=int, default=1024, help="Max texture dimension (default: 1024)")
    parser.add_argument("--action", default="idle", help="Animation action substring to freeze at frame 0")
    return parser.parse_args(argv)


def clear_scene():
    bpy.ops.wm.read_factory_settings(use_empty=True)


def find_glb(root_dir, filename):
    for dirpath, _, filenames in os.walk(root_dir):
        for fn in filenames:
            if fn.lower() == filename.lower():
                return os.path.join(dirpath, fn)
    return None


def freeze_idle_action(action_hint):
    matched = None
    for act in bpy.data.actions:
        if action_hint.lower() in act.name.lower():
            matched = act
            break
    if matched:
        for obj in bpy.data.objects:
            if obj.type == "ARMATURE":
                if not obj.animation_data:
                    obj.animation_data_create()
                obj.animation_data.action = matched
        bpy.context.scene.frame_set(int(matched.frame_range[0]))
        print(f"[INFO] 已绑定动画 '{matched.name}' 并定格至帧 {int(matched.frame_range[0])}")
    else:
        bpy.context.scene.frame_set(0)
        print("[WARN] 未找到匹配 idle 动画轨道，按当前默认姿态烘焙（可在 Blender GUI 中微调骨骼姿态后导出）")


def apply_armatures_to_meshes():
    bpy.ops.object.select_all(action="DESELECT")
    for obj in list(bpy.data.objects):
        if obj.type != "MESH":
            continue
        bpy.context.view_layer.objects.active = obj
        obj.select_set(True)
        for mod in list(obj.modifiers):
            if mod.type == "ARMATURE":
                try:
                    bpy.ops.object.modifier_apply(modifier=mod.name)
                except Exception as exc:
                    print(f"[WARN] 应用骨骼修改器失败 ({obj.name}.{mod.name}): {exc}")
        obj.select_set(False)

    # 移除已烘焙完毕的骨架与冗余动画轨道
    for obj in list(bpy.data.objects):
        if obj.type == "ARMATURE":
            bpy.data.objects.remove(obj, do_unlink=True)
    for act in list(bpy.data.actions):
        bpy.data.actions.remove(act, do_unlink=True)


def downscale_images(max_size):
    for img in bpy.data.images:
        w, h = img.size[0], img.size[1]
        if w <= 0 or h <= 0:
            continue
        longest = max(w, h)
        if longest > max_size:
            scale = max_size / float(longest)
            new_w = max(1, int(round(w * scale)))
            new_h = max(1, int(round(h * scale)))
            img.scale(new_w, new_h)
            print(f"[INFO] 压缩贴图 {img.name}: {w}x{h} -> {new_w}x{new_h}")


def main():
    args = parse_args()
    clear_scene()

    expected = [
        "weapon_rif_ak47.glb",
        "weapon_rif_ak47_mag.glb",
        "weapon_arms.glb",
        "glove_fullfinger.glb",
    ]
    imported = 0
    for fn in expected:
        path = find_glb(args.input, fn)
        if not path:
            print(f"[WARN] 未找到 {fn}，跳过")
            continue
        print(f"[INFO] 导入: {path}")
        bpy.ops.import_scene.gltf(filepath=path)
        imported += 1

    if imported == 0:
        print(f"[ERROR] 在 {args.input} 中未找到任何 AK-47 中间 GLB 文件，请先运行 export-cs2-viewmodel.ps1。")
        sys.exit(1)

    freeze_idle_action(args.action)
    apply_armatures_to_meshes()
    downscale_images(args.max_tex_size)

    out_dir = os.path.dirname(os.path.abspath(args.output))
    os.makedirs(out_dir, exist_ok=True)

    bpy.ops.export_scene.gltf(
        filepath=os.path.abspath(args.output),
        export_format="GLB",
        export_animations=False,
        export_texcoords=True,
        export_normals=True,
        export_materials="EXPORT",
        export_image_format="WEBP",
    )
    size_kb = os.path.getsize(args.output) / 1024.0
    print(f"[OK] 已导出预烘焙模型: {args.output} ({size_kb:.1f} KB)")


if __name__ == "__main__":
    main()
