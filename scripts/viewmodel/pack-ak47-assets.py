#!/usr/bin/env python3
"""Zero-Blender CS2 AK-47 viewmodel asset packer.

Reads raw Source2Viewer-CLI GLB exports + external PNG textures + ak47-idle-pose.json,
strips redundant meshes (body_legacy, worldmodel) and unused animations, garbage-collects
unreferenced glTF objects and binary buffers, compresses active textures to 1024px WebP
(quality=80), embeds them directly into each GLB's BIN chunk (mimeType: image/webp), and
validates every output GLB structurally.
"""

from __future__ import annotations

import argparse
import io
import json
import shutil
import struct
import sys
from pathlib import Path
from typing import Any

from PIL import Image

GLB_MAGIC = b"glTF"
GLB_VERSION = 2
CHUNK_JSON = 0x4E4F534A
CHUNK_BIN = 0x004E4942

COMPONENT_BYTE_SIZE = {
    5120: 1,  # BYTE
    5121: 1,  # UNSIGNED_BYTE
    5122: 2,  # SHORT
    5123: 2,  # UNSIGNED_SHORT
    5125: 4,  # UNSIGNED_INT
    5126: 4,  # FLOAT
}

TYPE_COMPONENT_COUNT = {
    "SCALAR": 1,
    "VEC2": 2,
    "VEC3": 3,
    "VEC4": 4,
    "MAT2": 4,
    "MAT3": 9,
    "MAT4": 16,
}

# Source relative paths inside the Source2Viewer export directory -> output filename & strip rules.
PACK_TARGETS = [
    {
        "src_rel": Path("weapons/models/ak47/weapon_rif_ak47.glb"),
        "dst_name": "weapon_rif_ak47.glb",
        "strip_node_substrings": ["body_legacy"],
        "strip_animations": True,
        "skeleton_only": False,
        "strip_textures": False,
    },
    {
        "src_rel": Path("weapons/models/ak47/weapon_rif_ak47_mag.glb"),
        "dst_name": "weapon_rif_ak47_mag.glb",
        "strip_node_substrings": [],
        "strip_animations": True,
        "skeleton_only": False,
        # Mag shares identical weapon_rif_ak47 PBR textures with weapon_rif_ak47.glb at runtime.
        "strip_textures": True,
    },
    {
        "src_rel": Path("weapons/models/shared/arms/weapon_arms.glb"),
        "dst_name": "weapon_arms.glb",
        "strip_node_substrings": [],
        "strip_animations": True,
        # weapon_arms mesh is hidden at runtime; only its 82-bone skeleton hierarchy is used for bonemerge.
        "skeleton_only": True,
        "strip_textures": True,
    },
    {
        "src_rel": Path("agents/models/shared/arms/glove_fullfinger/glove_fullfinger.glb"),
        "dst_name": "glove_fullfinger.glb",
        "strip_node_substrings": ["worldmodel"],
        "strip_animations": True,
        "skeleton_only": False,
        "strip_textures": False,
    },
]


def read_glb(path: Path) -> tuple[dict[str, Any], bytes]:
    data = path.read_bytes()
    if len(data) < 20:
        raise ValueError(f"{path.name}: file too small to be a GLB")
    magic, version, total_len = struct.unpack_from("<4sII", data, 0)
    if magic != GLB_MAGIC or version != GLB_VERSION:
        raise ValueError(f"{path.name}: invalid GLB header ({magic!r}, v{version})")
    if total_len != len(data):
        raise ValueError(f"{path.name}: declared length {total_len} != actual {len(data)}")

    offset = 12
    gltf_json: dict[str, Any] | None = None
    bin_data = b""

    while offset < len(data):
        if offset + 8 > len(data):
            raise ValueError(f"{path.name}: truncated chunk header at {offset}")
        chunk_len, chunk_type = struct.unpack_from("<II", data, offset)
        offset += 8
        chunk_bytes = data[offset : offset + chunk_len]
        if len(chunk_bytes) != chunk_len:
            raise ValueError(f"{path.name}: truncated chunk payload at {offset}")
        offset += chunk_len
        if chunk_type == CHUNK_JSON:
            gltf_json = json.loads(chunk_bytes.decode("utf-8"))
        elif chunk_type == CHUNK_BIN:
            bin_data = chunk_bytes

    if gltf_json is None:
        raise ValueError(f"{path.name}: missing JSON chunk")
    return gltf_json, bin_data


def write_glb(path: Path, gltf: dict[str, Any], bin_data: bytes) -> None:
    json_bytes = json.dumps(gltf, separators=(",", ":"), ensure_ascii=False).encode("utf-8")
    json_pad = (4 - (len(json_bytes) % 4)) % 4
    json_bytes += b" " * json_pad

    bin_pad = (4 - (len(bin_data) % 4)) % 4
    padded_bin = bin_data + (b"\x00" * bin_pad)

    total_len = 12 + 8 + len(json_bytes)
    if padded_bin:
        total_len += 8 + len(padded_bin)

    out = bytearray()
    out += struct.pack("<4sII", GLB_MAGIC, GLB_VERSION, total_len)
    out += struct.pack("<II", len(json_bytes), CHUNK_JSON)
    out += json_bytes
    if padded_bin:
        out += struct.pack("<II", len(padded_bin), CHUNK_BIN)
        out += padded_bin

    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(bytes(out))


def _collect_texture_indices(obj: Any, out: set[int]) -> None:
    if isinstance(obj, dict):
        for k, v in obj.items():
            if k.endswith("Texture") and isinstance(v, dict) and isinstance(v.get("index"), int):
                out.add(v["index"])
            else:
                _collect_texture_indices(v, out)
    elif isinstance(obj, list):
        for item in obj:
            _collect_texture_indices(item, out)


def _remap_texture_indices(obj: Any, tex_map: dict[int, int]) -> None:
    if isinstance(obj, dict):
        for k, v in obj.items():
            if k.endswith("Texture") and isinstance(v, dict) and isinstance(v.get("index"), int):
                v["index"] = tex_map[v["index"]]
            else:
                _remap_texture_indices(v, tex_map)
    elif isinstance(obj, list):
        for item in obj:
            _remap_texture_indices(item, tex_map)


def _strip_texture_refs(obj: Any) -> None:
    if isinstance(obj, dict):
        for k in list(obj.keys()):
            if k.endswith("Texture"):
                del obj[k]
            else:
                _strip_texture_refs(obj[k])
    elif isinstance(obj, list):
        for item in obj:
            _strip_texture_refs(item)


def _material_uses_texcoord(mat: dict[str, Any], texcoord_idx: int) -> bool:
    found = False

    def walk(obj: Any) -> None:
        nonlocal found
        if found:
            return
        if isinstance(obj, dict):
            for k, v in obj.items():
                if k.endswith("Texture") and isinstance(v, dict):
                    if v.get("texCoord", 0) == texcoord_idx:
                        found = True
                        return
                else:
                    walk(v)
        elif isinstance(obj, list):
            for item in obj:
                walk(item)

    walk(mat)
    return found


def _try_quantize_float_weights_u8(
    acc: dict[str, Any],
    bv: dict[str, Any],
    src_bin: bytes,
) -> bytes | None:
    """Losslessly quantize FLOAT VEC4 WEIGHTS_0 to normalized UNSIGNED_BYTE if exact (err < 1e-6)."""
    if acc.get("componentType") != 5126 or acc.get("type") != "VEC4":
        return None
    if bv.get("byteStride") not in (None, 16) or acc.get("byteOffset", 0) != 0:
        return None
    count = acc["count"]
    src_off = bv.get("byteOffset", 0)
    src_len = bv["byteLength"]
    if src_len != count * 16:
        return None
    raw = src_bin[src_off : src_off + src_len]
    vals = struct.unpack(f"<{count * 4}f", raw)
    out = bytearray(count * 4)
    for idx, val in enumerate(vals):
        if val < -1e-6 or val > 1.0 + 1e-6:
            return None
        q = int(round(val * 255.0))
        if abs(val - (q / 255.0)) > 1e-6:
            return None
        out[idx] = max(0, min(255, q))
    return bytes(out)


def encode_image_to_webp(img_path: Path, max_size: int, quality: int) -> bytes:
    with Image.open(img_path) as img:
        w, h = img.size
        has_alpha = img.mode in ("RGBA", "LA") or (
            img.mode == "P" and "transparency" in img.info
        )
        converted = img.convert("RGBA" if has_alpha else "RGB")
        if max(w, h) > max_size:
            scale = max_size / float(max(w, h))
            new_w = max(1, int(round(w * scale)))
            new_h = max(1, int(round(h * scale)))
            converted = converted.resize((new_w, new_h), Image.Resampling.LANCZOS)
        buf = io.BytesIO()
        converted.save(buf, format="WEBP", quality=quality, method=6)
        return buf.getvalue()


def pack_glb(
    src_path: Path,
    dst_path: Path,
    strip_node_substrings: list[str],
    strip_animations: bool,
    max_size: int,
    quality: int,
    skeleton_only: bool = False,
    strip_textures: bool = False,
    preserve_webp: bool = False,
) -> dict[str, Any]:
    gltf, src_bin = read_glb(src_path)

    nodes = gltf.get("nodes", [])
    meshes = gltf.get("meshes", [])
    skins = gltf.get("skins", [])
    materials = gltf.get("materials", [])
    textures = gltf.get("textures", [])
    samplers = gltf.get("samplers", [])
    images = gltf.get("images", [])
    accessors = gltf.get("accessors", [])
    buffer_views = gltf.get("bufferViews", [])

    # 1. Determine nodes to strip by name substring (plus leaf mesh-only nodes in skeleton_only mode).
    stripped_nodes: set[int] = set()
    if strip_node_substrings:
        for idx, node in enumerate(nodes):
            name = node.get("name", "")
            if any(sub in name for sub in strip_node_substrings):
                stripped_nodes.add(idx)

    if skeleton_only:
        for idx, node in enumerate(nodes):
            if "mesh" in node and not node.get("children"):
                stripped_nodes.add(idx)

    # Prune stripped nodes from scenes and parent children lists.
    for scene in gltf.get("scenes", []):
        if "nodes" in scene:
            scene["nodes"] = [n for n in scene["nodes"] if n not in stripped_nodes]
    for node in nodes:
        if "children" in node:
            node["children"] = [c for c in node["children"] if c not in stripped_nodes]

    if strip_animations:
        gltf.pop("animations", None)

    # 2. Traverse reachability graph starting from scenes[*].nodes.
    used_nodes: set[int] = set()
    used_meshes: set[int] = set()
    used_skins: set[int] = set()

    stack: list[int] = []
    for scene in gltf.get("scenes", []):
        stack.extend(scene.get("nodes", []))

    if skeleton_only:
        # Preserve skin joint definitions so Three.js GLTFLoader marks every joint as THREE.Bone.
        for s_idx, skin in enumerate(skins):
            used_skins.add(s_idx)
            for joint in skin.get("joints", []):
                if joint not in stripped_nodes:
                    stack.append(joint)
            if "skeleton" in skin and skin["skeleton"] not in stripped_nodes:
                stack.append(skin["skeleton"])

    while stack:
        n_idx = stack.pop()
        if n_idx in used_nodes or n_idx in stripped_nodes:
            continue
        used_nodes.add(n_idx)
        node = nodes[n_idx]
        for child in node.get("children", []):
            if child not in used_nodes:
                stack.append(child)
        if not skeleton_only:
            if "mesh" in node:
                used_meshes.add(node["mesh"])
            if "skin" in node:
                s_idx = node["skin"]
                if s_idx not in used_skins:
                    used_skins.add(s_idx)
                    skin = skins[s_idx]
                    for joint in skin.get("joints", []):
                        if joint not in used_nodes:
                            stack.append(joint)
                    if "skeleton" in skin and skin["skeleton"] not in used_nodes:
                        stack.append(skin["skeleton"])

    used_materials: set[int] = set()
    used_accessors: set[int] = set()
    stripped_prim_attrs: dict[tuple[int, int], set[str]] = {}
    weight_acc_indices: set[int] = set()

    for m_idx in used_meshes:
        mesh = meshes[m_idx]
        for p_idx, prim in enumerate(mesh.get("primitives", [])):
            mat_idx = prim.get("material")
            mat_uses_uv1 = False
            if mat_idx is not None:
                used_materials.add(mat_idx)
                mat_uses_uv1 = _material_uses_texcoord(materials[mat_idx], 1)
            if "indices" in prim:
                used_accessors.add(prim["indices"])
            for attr_name, acc_idx in prim.get("attributes", {}).items():
                # Drop unreferenced TEXCOORD_1 channels when no texture binds texCoord=1.
                if attr_name == "TEXCOORD_1" and not mat_uses_uv1:
                    stripped_prim_attrs.setdefault((m_idx, p_idx), set()).add(attr_name)
                    continue
                if attr_name == "WEIGHTS_0":
                    weight_acc_indices.add(acc_idx)
                used_accessors.add(acc_idx)
            for target in prim.get("targets", []):
                for acc_idx in target.values():
                    used_accessors.add(acc_idx)

    if not skeleton_only:
        for s_idx in used_skins:
            skin = skins[s_idx]
            if "inverseBindMatrices" in skin:
                used_accessors.add(skin["inverseBindMatrices"])

    used_textures: set[int] = set()
    if not strip_textures and not skeleton_only:
        for mat_idx in used_materials:
            _collect_texture_indices(materials[mat_idx], used_textures)

    used_images: set[int] = set()
    used_samplers: set[int] = set()
    for t_idx in used_textures:
        tex = textures[t_idx]
        if "source" in tex:
            used_images.add(tex["source"])
        if "sampler" in tex:
            used_samplers.add(tex["sampler"])

    # Detect FLOAT WEIGHTS_0 accessors that can be losslessly quantized to normalized UNSIGNED_BYTE.
    quantized_weights: dict[int, bytes] = {}
    bv_ref_counts: dict[int, int] = {}
    for a_idx in used_accessors:
        acc = accessors[a_idx]
        if "bufferView" in acc:
            bv_i = acc["bufferView"]
            bv_ref_counts[bv_i] = bv_ref_counts.get(bv_i, 0) + 1
    for a_idx in weight_acc_indices:
        acc = accessors[a_idx]
        bv_i = acc.get("bufferView")
        if bv_i is None or bv_ref_counts.get(bv_i, 0) != 1:
            continue
        q_bytes = _try_quantize_float_weights_u8(acc, buffer_views[bv_i], src_bin)
        if q_bytes is not None:
            quantized_weights[a_idx] = q_bytes

    used_buffer_views: set[int] = set()
    for a_idx in used_accessors:
        acc = accessors[a_idx]
        if "bufferView" in acc:
            used_buffer_views.add(acc["bufferView"])
        sparse = acc.get("sparse")
        if sparse:
            if "bufferView" in sparse.get("indices", {}):
                used_buffer_views.add(sparse["indices"]["bufferView"])
            if "bufferView" in sparse.get("values", {}):
                used_buffer_views.add(sparse["values"]["bufferView"])

    # 3. Build index remap tables (preserving original relative order).
    def build_remap(used: set[int]) -> dict[int, int]:
        return {old_i: new_i for new_i, old_i in enumerate(sorted(used))}

    node_map = build_remap(used_nodes)
    mesh_map = build_remap(used_meshes)
    skin_map = build_remap(used_skins)
    mat_map = build_remap(used_materials)
    tex_map = build_remap(used_textures)
    sampler_map = build_remap(used_samplers)
    img_map = build_remap(used_images)
    acc_map = build_remap(used_accessors)
    bv_map = build_remap(used_buffer_views)

    # 4. Rebuild arrays with remapped references.
    for scene in gltf.get("scenes", []):
        if "nodes" in scene:
            scene["nodes"] = [node_map[n] for n in scene["nodes"] if n in node_map]

    new_nodes = []
    for old_i in sorted(used_nodes):
        node = dict(nodes[old_i])
        if "children" in node:
            children = [node_map[c] for c in node["children"] if c in node_map]
            if children:
                node["children"] = children
            else:
                node.pop("children", None)
        if skeleton_only:
            node.pop("mesh", None)
            node.pop("skin", None)
        else:
            if "mesh" in node:
                node["mesh"] = mesh_map[node["mesh"]]
            if "skin" in node:
                node["skin"] = skin_map[node["skin"]]
        new_nodes.append(node)

    new_meshes = []
    for old_i in sorted(used_meshes):
        mesh = json.loads(json.dumps(meshes[old_i]))
        for p_idx, prim in enumerate(mesh.get("primitives", [])):
            drop_attrs = stripped_prim_attrs.get((old_i, p_idx), set())
            if "material" in prim:
                prim["material"] = mat_map[prim["material"]]
            if "indices" in prim:
                prim["indices"] = acc_map[prim["indices"]]
            if "attributes" in prim:
                prim["attributes"] = {
                    k: acc_map[v]
                    for k, v in prim["attributes"].items()
                    if k not in drop_attrs
                }
            if "targets" in prim:
                prim["targets"] = [
                    {k: acc_map[v] for k, v in t.items()} for t in prim["targets"]
                ]
        new_meshes.append(mesh)

    new_skins = []
    for old_i in sorted(used_skins):
        skin = dict(skins[old_i])
        skin["joints"] = [node_map[j] for j in skin.get("joints", []) if j in node_map]
        if "skeleton" in skin and skin["skeleton"] in node_map:
            skin["skeleton"] = node_map[skin["skeleton"]]
        else:
            skin.pop("skeleton", None)
        if skeleton_only:
            skin.pop("inverseBindMatrices", None)
        elif "inverseBindMatrices" in skin:
            skin["inverseBindMatrices"] = acc_map[skin["inverseBindMatrices"]]
        new_skins.append(skin)

    new_materials = []
    for old_i in sorted(used_materials):
        mat = json.loads(json.dumps(materials[old_i]))
        # Strip unused Source 2 .vmat export metadata.
        mat.pop("extras", None)
        if strip_textures:
            _strip_texture_refs(mat)
        else:
            _remap_texture_indices(mat, tex_map)
        new_materials.append(mat)

    new_samplers = [dict(samplers[old_i]) for old_i in sorted(used_samplers)]

    # 5. Repack BIN buffer: geometry/skin bufferViews first, then embedded WebP images.
    new_bin = bytearray()
    new_buffer_views: list[dict[str, Any]] = []

    def append_to_bin(payload: bytes) -> tuple[int, int]:
        pad = (4 - (len(new_bin) % 4)) % 4
        if pad:
            new_bin.extend(b"\x00" * pad)
        offset = len(new_bin)
        new_bin.extend(payload)
        return offset, len(payload)

    quantized_bv_payloads = {
        accessors[a_idx]["bufferView"]: payload
        for a_idx, payload in quantized_weights.items()
    }

    for old_i in sorted(used_buffer_views):
        bv = dict(buffer_views[old_i])
        if old_i in quantized_bv_payloads:
            raw = quantized_bv_payloads[old_i]
            bv["byteStride"] = 4
        else:
            src_off = bv.get("byteOffset", 0)
            src_len = bv["byteLength"]
            raw = src_bin[src_off : src_off + src_len]
            if len(raw) != src_len:
                raise ValueError(f"{src_path.name}: bufferView {old_i} out of BIN bounds")
        new_off, new_len = append_to_bin(raw)
        bv["buffer"] = 0
        bv["byteOffset"] = new_off
        bv["byteLength"] = new_len
        new_buffer_views.append(bv)

    new_accessors = []
    for old_i in sorted(used_accessors):
        acc = json.loads(json.dumps(accessors[old_i]))
        if old_i in quantized_weights:
            acc["componentType"] = 5121
            acc["normalized"] = True
            acc.pop("min", None)
            acc.pop("max", None)
        if "bufferView" in acc:
            acc["bufferView"] = bv_map[acc["bufferView"]]
        if "sparse" in acc:
            if "bufferView" in acc["sparse"].get("indices", {}):
                acc["sparse"]["indices"]["bufferView"] = bv_map[
                    acc["sparse"]["indices"]["bufferView"]
                ]
            if "bufferView" in acc["sparse"].get("values", {}):
                acc["sparse"]["values"]["bufferView"] = bv_map[
                    acc["sparse"]["values"]["bufferView"]
                ]
        new_accessors.append(acc)

    new_images: list[dict[str, Any]] = []
    embedded_image_bytes = 0
    for old_i in sorted(used_images):
        img_def = dict(images[old_i])
        uri = img_def.get("uri")
        if uri:
            img_file = (src_path.parent / uri).resolve()
            if not img_file.is_file():
                raise FileNotFoundError(f"{src_path.name}: missing texture {img_file}")
            webp_bytes = encode_image_to_webp(img_file, max_size=max_size, quality=quality)
        elif "bufferView" in img_def:
            old_bv = buffer_views[img_def["bufferView"]]
            raw = src_bin[
                old_bv.get("byteOffset", 0) : old_bv.get("byteOffset", 0) + old_bv["byteLength"]
            ]
            with Image.open(io.BytesIO(raw)) as pil_img:
                already_webp = (
                    preserve_webp
                    and img_def.get("mimeType") == "image/webp"
                    and raw[:4] == b"RIFF"
                    and raw[8:12] == b"WEBP"
                    and max(pil_img.size) <= max_size
                )
                if already_webp:
                    webp_bytes = raw
                else:
                    has_alpha = pil_img.mode in ("RGBA", "LA")
                    converted = pil_img.convert("RGBA" if has_alpha else "RGB")
                    if max(converted.size) > max_size:
                        scale = max_size / float(max(converted.size))
                        converted = converted.resize(
                            (
                                max(1, int(round(converted.width * scale))),
                                max(1, int(round(converted.height * scale))),
                            ),
                            Image.Resampling.LANCZOS,
                        )
                    buf = io.BytesIO()
                    converted.save(buf, format="WEBP", quality=quality, method=6)
                    webp_bytes = buf.getvalue()
        else:
            raise ValueError(f"{src_path.name}: image {old_i} has neither uri nor bufferView")

        embedded_image_bytes += len(webp_bytes)
        bv_off, bv_len = append_to_bin(webp_bytes)
        bv_idx = len(new_buffer_views)
        new_buffer_views.append(
            {
                "buffer": 0,
                "byteOffset": bv_off,
                "byteLength": bv_len,
            }
        )
        new_img: dict[str, Any] = {
            "bufferView": bv_idx,
            "mimeType": "image/webp",
        }
        if "name" in img_def:
            new_img["name"] = img_def["name"]
        new_images.append(new_img)

    new_textures = []
    for old_i in sorted(used_textures):
        tex = json.loads(json.dumps(textures[old_i]))
        if "sampler" in tex:
            tex["sampler"] = sampler_map[tex["sampler"]]
        if "source" in tex:
            new_src_idx = img_map[tex["source"]]
            tex["source"] = new_src_idx
            ext = tex.setdefault("extensions", {})
            ext["EXT_texture_webp"] = {"source": new_src_idx}
        new_textures.append(tex)

    # 6. Assemble cleaned glTF JSON.
    gltf["nodes"] = new_nodes
    if new_meshes:
        gltf["meshes"] = new_meshes
    else:
        gltf.pop("meshes", None)
    if new_skins:
        gltf["skins"] = new_skins
    else:
        gltf.pop("skins", None)
    if new_materials:
        gltf["materials"] = new_materials
    else:
        gltf.pop("materials", None)
    if new_textures:
        gltf["textures"] = new_textures
    else:
        gltf.pop("textures", None)
    if new_samplers:
        gltf["samplers"] = new_samplers
    else:
        gltf.pop("samplers", None)
    ext_used = [e for e in gltf.get("extensionsUsed", []) if e != "EXT_texture_webp"]
    if new_images:
        gltf["images"] = new_images
        ext_used.append("EXT_texture_webp")
    else:
        gltf.pop("images", None)
    if ext_used:
        gltf["extensionsUsed"] = ext_used
    else:
        gltf.pop("extensionsUsed", None)

    if new_accessors:
        gltf["accessors"] = new_accessors
    else:
        gltf.pop("accessors", None)
    if new_buffer_views:
        gltf["bufferViews"] = new_buffer_views
    else:
        gltf.pop("bufferViews", None)
    if new_bin:
        gltf["buffers"] = [{"byteLength": len(new_bin)}]
    else:
        gltf.pop("buffers", None)

    write_glb(dst_path, gltf, bytes(new_bin))
    return {
        "name": dst_path.name,
        "output_bytes": dst_path.stat().st_size,
        "meshes": [m.get("name", "") for m in new_meshes],
        "images": len(new_images),
        "embedded_image_bytes": embedded_image_bytes,
    }


def validate_glb(path: Path, forbidden_node_substrings: list[str] | None = None) -> None:
    gltf, bin_data = read_glb(path)
    buffers = gltf.get("buffers", [])
    bvs = gltf.get("bufferViews", [])
    if bvs:
        if len(buffers) != 1:
            raise ValueError(f"{path.name}: expected 1 buffer, got {len(buffers)}")
        buf_len = buffers[0]["byteLength"]
        if buf_len > len(bin_data):
            raise ValueError(f"{path.name}: buffer byteLength {buf_len} > BIN chunk {len(bin_data)}")
    else:
        buf_len = 0

    for idx, bv in enumerate(bvs):
        off = bv.get("byteOffset", 0)
        length = bv["byteLength"]
        if off < 0 or off + length > buf_len:
            raise ValueError(
                f"{path.name}: bufferView[{idx}] ({off}..{off+length}) out of buffer ({buf_len})"
            )
        if off % 4 != 0:
            raise ValueError(f"{path.name}: bufferView[{idx}] offset {off} is not 4-byte aligned")

    for idx, acc in enumerate(gltf.get("accessors", [])):
        if "bufferView" not in acc:
            continue
        bv_idx = acc["bufferView"]
        if not (0 <= bv_idx < len(bvs)):
            raise ValueError(f"{path.name}: accessor[{idx}] invalid bufferView {bv_idx}")
        bv = bvs[bv_idx]
        comp_size = COMPONENT_BYTE_SIZE[acc["componentType"]]
        comp_count = TYPE_COMPONENT_COUNT[acc["type"]]
        elem_size = comp_size * comp_count
        stride = bv.get("byteStride", elem_size)
        count = acc["count"]
        acc_off = acc.get("byteOffset", 0)
        span = acc_off + (stride * (count - 1) + elem_size if count > 0 else 0)
        if span > bv["byteLength"]:
            raise ValueError(
                f"{path.name}: accessor[{idx}] span {span} > bufferView[{bv_idx}] len {bv['byteLength']}"
            )

    nodes = gltf.get("nodes", [])
    meshes = gltf.get("meshes", [])
    skins = gltf.get("skins", [])
    materials = gltf.get("materials", [])
    textures = gltf.get("textures", [])
    images = gltf.get("images", [])

    for sub in forbidden_node_substrings or []:
        for node in nodes:
            if sub in node.get("name", ""):
                raise ValueError(f"{path.name}: forbidden node '{node.get('name')}' still present")
        for mesh in meshes:
            if sub in mesh.get("name", ""):
                raise ValueError(f"{path.name}: forbidden mesh '{mesh.get('name')}' still present")

    for idx, img in enumerate(images):
        if "uri" in img:
            raise ValueError(f"{path.name}: image[{idx}] still has external uri {img['uri']!r}")
        if img.get("mimeType") != "image/webp":
            raise ValueError(f"{path.name}: image[{idx}] mimeType is {img.get('mimeType')!r}")
        bv_idx = img.get("bufferView")
        if bv_idx is None or not (0 <= bv_idx < len(bvs)):
            raise ValueError(f"{path.name}: image[{idx}] invalid bufferView {bv_idx}")
        bv = bvs[bv_idx]
        raw = bin_data[bv.get("byteOffset", 0) : bv.get("byteOffset", 0) + bv["byteLength"]]
        if not (raw[:4] == b"RIFF" and raw[8:12] == b"WEBP"):
            raise ValueError(f"{path.name}: image[{idx}] payload is not valid WebP")
        with Image.open(io.BytesIO(raw)) as pil_img:
            pil_img.verify()

    for idx, tex in enumerate(textures):
        src = tex.get("source")
        if src is not None and not (0 <= src < len(images)):
            raise ValueError(f"{path.name}: texture[{idx}] invalid source {src}")
        webp_ext = tex.get("extensions", {}).get("EXT_texture_webp", {})
        if "source" in webp_ext and not (0 <= webp_ext["source"] < len(images)):
            raise ValueError(f"{path.name}: texture[{idx}] invalid EXT_texture_webp source")

    for idx, node in enumerate(nodes):
        for c in node.get("children", []):
            if not (0 <= c < len(nodes)):
                raise ValueError(f"{path.name}: node[{idx}] invalid child {c}")
        if "mesh" in node and not (0 <= node["mesh"] < len(meshes)):
            raise ValueError(f"{path.name}: node[{idx}] invalid mesh {node['mesh']}")
        if "skin" in node and not (0 <= node["skin"] < len(skins)):
            raise ValueError(f"{path.name}: node[{idx}] invalid skin {node['skin']}")

    for idx, skin in enumerate(skins):
        for j in skin.get("joints", []):
            if not (0 <= j < len(nodes)):
                raise ValueError(f"{path.name}: skin[{idx}] invalid joint {j}")
        if "skeleton" in skin and not (0 <= skin["skeleton"] < len(nodes)):
            raise ValueError(f"{path.name}: skin[{idx}] invalid skeleton {skin['skeleton']}")

    for idx, mesh in enumerate(meshes):
        for prim in mesh.get("primitives", []):
            if "material" in prim and not (0 <= prim["material"] < len(materials)):
                raise ValueError(f"{path.name}: mesh[{idx}] invalid material {prim['material']}")


def main() -> int:
    repo_root = Path(__file__).resolve().parents[2]
    parser = argparse.ArgumentParser(description="Pack CS2 AK-47 viewmodel GLBs with embedded WebP textures.")
    parser.add_argument(
        "--src",
        type=Path,
        default=repo_root / ".tmp" / "viewmodel-export" / "ak47",
        help="Source directory containing Source2Viewer-CLI exports and ak47-idle-pose.json",
    )
    parser.add_argument(
        "--dst",
        type=Path,
        default=repo_root / "frontend" / "public" / "models" / "ak47",
        help="Output directory for self-contained packed GLBs and pose JSON",
    )
    parser.add_argument(
        "--optimize-in-place",
        action="store_true",
        help="Losslessly optimize already-packed GLBs inside --dst without re-encoding WebP textures",
    )
    parser.add_argument("--max-size", type=int, default=1024, help="Max texture dimension in pixels")
    parser.add_argument("--quality", type=int, default=80, help="WebP quality (1-100)")
    args = parser.parse_args()

    dst_dir: Path = args.dst.resolve()
    if args.optimize_in_place:
        if not dst_dir.is_dir():
            print(f"ERROR: target directory not found: {dst_dir}", file=sys.stderr)
            return 1
        total_before = 0
        total_after = 0
        for target in PACK_TARGETS:
            glb_path = dst_dir / target["dst_name"]
            if not glb_path.is_file():
                print(f"ERROR: missing GLB: {glb_path}", file=sys.stderr)
                return 1
            before_bytes = glb_path.stat().st_size
            total_before += before_bytes
            stats = pack_glb(
                src_path=glb_path,
                dst_path=glb_path,
                strip_node_substrings=target["strip_node_substrings"],
                strip_animations=target["strip_animations"],
                max_size=args.max_size,
                quality=args.quality,
                skeleton_only=target.get("skeleton_only", False),
                strip_textures=target.get("strip_textures", False),
                preserve_webp=True,
            )
            validate_glb(glb_path, forbidden_node_substrings=target["strip_node_substrings"])
            after_bytes = stats["output_bytes"]
            total_after += after_bytes
            saved = before_bytes - after_bytes
            pct = (saved / before_bytes * 100.0) if before_bytes else 0.0
            print(
                f"[OK] {stats['name']:26s} "
                f"{before_bytes/1024:7.1f} KB -> {after_bytes/1024:7.1f} KB "
                f"(-{saved/1024:.1f} KB / -{pct:.1f}%, images={stats['images']})"
            )
        saved_total = total_before - total_after
        pct_total = (saved_total / total_before * 100.0) if total_before else 0.0
        print(
            f"TOTAL GLBs: {total_before:,} B ({total_before/(1024*1024):.3f} MiB) -> "
            f"{total_after:,} B ({total_after/(1024*1024):.3f} MiB) "
            f"[saved {saved_total:,} B / -{pct_total:.1f}%]"
        )
        return 0

    src_dir: Path = args.src.resolve()
    if not src_dir.is_dir():
        print(f"ERROR: source directory not found: {src_dir}", file=sys.stderr)
        return 1

    dst_dir.mkdir(parents=True, exist_ok=True)

    total_bytes = 0
    for target in PACK_TARGETS:
        src_glb = src_dir / target["src_rel"]
        dst_glb = dst_dir / target["dst_name"]
        stats = pack_glb(
            src_path=src_glb,
            dst_path=dst_glb,
            strip_node_substrings=target["strip_node_substrings"],
            strip_animations=target["strip_animations"],
            max_size=args.max_size,
            quality=args.quality,
            skeleton_only=target.get("skeleton_only", False),
            strip_textures=target.get("strip_textures", False),
            preserve_webp=False,
        )
        validate_glb(dst_glb, forbidden_node_substrings=target["strip_node_substrings"])
        total_bytes += stats["output_bytes"]
        print(
            f"[OK] {stats['name']:26s} "
            f"{stats['output_bytes']/1024:7.1f} KB "
            f"(images={stats['images']}, webp={stats['embedded_image_bytes']/1024:.1f} KB, "
            f"meshes={stats['meshes']})"
        )

    pose_src = src_dir / "ak47-idle-pose.json"
    pose_dst = dst_dir / "ak47-idle-pose.json"
    if not pose_src.is_file():
        print(f"ERROR: missing pose file: {pose_src}", file=sys.stderr)
        return 1
    shutil.copyfile(pose_src, pose_dst)
    # Validate JSON parses cleanly
    pose_data = json.loads(pose_dst.read_text(encoding="utf-8"))
    total_bytes += pose_dst.stat().st_size
    print(
        f"[OK] {pose_dst.name:26s} "
        f"{pose_dst.stat().st_size/1024:7.1f} KB "
        f"(bones={pose_data.get('boneCount')})"
    )
    print(f"TOTAL: {total_bytes/1024:.1f} KB ({total_bytes/(1024*1024):.2f} MB)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
