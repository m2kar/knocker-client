"""Derive the macOS icon's rounded, inset artwork from the PWA SVG."""
from pathlib import Path
from xml.etree import ElementTree as ET

svg = "http://www.w3.org/2000/svg"
ET.register_namespace("", svg)
root = ET.Element(f"{{{svg}}}svg", viewBox="0 0 512 512", width="512", height="512")
definition = ET.SubElement(root, f"{{{svg}}}defs")
clip = ET.SubElement(definition, f"{{{svg}}}clipPath", id="rounded")
ET.SubElement(clip, f"{{{svg}}}rect", x="51.2", y="51.2", width="409.6", height="409.6", rx="92")
content = ET.SubElement(root, f"{{{svg}}}g", {"clip-path": "url(#rounded)"})
artwork = ET.parse("pwa/icon.svg").getroot()
artwork.attrib.update(x="51.2", y="51.2", width="409.6", height="409.6")
content.append(artwork)
print(ET.tostring(root, encoding="unicode"))
