(function (global) {
  const ZIP_SIGNATURE_LOCAL_FILE = 0x04034b50;
  const ZIP_SIGNATURE_CENTRAL_DIR = 0x02014b50;
  const ZIP_SIGNATURE_END_OF_CENTRAL_DIR = 0x06054b50;
  const TEXT_DECODER = new TextDecoder("utf-8");

  function columnRefToIndex(ref) {
    if (!ref) return 0;
    const match = ref.match(/^[A-Z]+/i);
    if (!match) return 0;
    let result = 0;
    const letters = match[0].toUpperCase();
    for (let i = 0; i < letters.length; i += 1) {
      result = result * 26 + (letters.charCodeAt(i) - 64);
    }
    return result - 1;
  }

  function getTextFromRichNode(node) {
    if (!node) return "";
    if (node.nodeType === 3) {
      return node.textContent || "";
    }
    let result = "";
    node.childNodes.forEach((child) => {
      result += getTextFromRichNode(child);
    });
    return result;
  }

  function parseSharedStrings(xmlText) {
    if (!xmlText) return [];
    const doc = new DOMParser().parseFromString(xmlText, "application/xml");
    const items = doc.getElementsByTagName("si");
    const list = [];
    for (let i = 0; i < items.length; i += 1) {
      const si = items[i];
      const tNode = si.querySelector("t");
      if (tNode) {
        list.push(tNode.textContent || "");
        continue;
      }
      const rich = si.querySelector("r") || si;
      list.push(getTextFromRichNode(rich) || "");
    }
    return list;
  }

  function parseHeaderRow(sheetXml, sharedStrings) {
    const doc = new DOMParser().parseFromString(sheetXml, "application/xml");
    const rows = doc.getElementsByTagName("row");
    if (!rows.length) return [];
    const headerRow = rows[0];
    const cells = headerRow.getElementsByTagName("c");
    const headers = [];
    for (let i = 0; i < cells.length; i += 1) {
      const cell = cells[i];
      const ref = cell.getAttribute("r") || "";
      const colIndex = columnRefToIndex(ref);
      const type = cell.getAttribute("t") || "";
      const vNode = cell.getElementsByTagName("v")[0];
      const isNode = cell.getElementsByTagName("is")[0];
      let value = "";
      if (type === "s" && vNode) {
        const idx = parseInt(vNode.textContent || "0", 10);
        value = (sharedStrings[idx] || "").trim();
      } else if (isNode) {
        value = (isNode.textContent || "").trim();
      } else if (vNode) {
        value = (vNode.textContent || "").trim();
      }
      headers[colIndex] = value;
    }
    return headers;
  }

  function findEndOfCentralDirectory(dataView) {
    const totalLength = dataView.byteLength;
    const maxCommentLength = 0xffff;
    const start = Math.max(0, totalLength - (maxCommentLength + 22));
    for (let offset = totalLength - 22; offset >= start; offset -= 1) {
      if (dataView.getUint32(offset, true) === ZIP_SIGNATURE_END_OF_CENTRAL_DIR) {
        return offset;
      }
    }
    throw new Error("无效的Excel文件：无法定位中央目录");
  }

  function parseCentralDirectory(buffer) {
    const dataView = new DataView(buffer);
    const eocdOffset = findEndOfCentralDirectory(dataView);
    const totalEntries = dataView.getUint16(eocdOffset + 10, true);
    let centralDirOffset = dataView.getUint32(eocdOffset + 16, true);
    const entries = {};
    for (let i = 0; i < totalEntries; i += 1) {
      const signature = dataView.getUint32(centralDirOffset, true);
      if (signature !== ZIP_SIGNATURE_CENTRAL_DIR) {
        break;
      }
      const compression = dataView.getUint16(centralDirOffset + 10, true);
      const compressedSize = dataView.getUint32(centralDirOffset + 20, true);
      const uncompressedSize = dataView.getUint32(centralDirOffset + 24, true);
      const fileNameLength = dataView.getUint16(centralDirOffset + 28, true);
      const extraLength = dataView.getUint16(centralDirOffset + 30, true);
      const commentLength = dataView.getUint16(centralDirOffset + 32, true);
      const localHeaderOffset = dataView.getUint32(centralDirOffset + 42, true);
      const fileNameBytes = new Uint8Array(buffer, centralDirOffset + 46, fileNameLength);
      const fileName = TEXT_DECODER.decode(fileNameBytes);
      entries[fileName] = {
        compression,
        compressedSize,
        uncompressedSize,
        localHeaderOffset,
      };
      centralDirOffset += 46 + fileNameLength + extraLength + commentLength;
    }
    return entries;
  }

  function readEntryRaw(buffer, entry) {
    const dataView = new DataView(buffer);
    const offset = entry.localHeaderOffset;
    if (dataView.getUint32(offset, true) !== ZIP_SIGNATURE_LOCAL_FILE) {
      throw new Error("无效的ZIP文件结构");
    }
    const fileNameLength = dataView.getUint16(offset + 26, true);
    const extraLength = dataView.getUint16(offset + 28, true);
    const dataStart = offset + 30 + fileNameLength + extraLength;
    return new Uint8Array(buffer, dataStart, entry.compressedSize);
  }

  async function inflateRaw(data) {
    if (typeof DecompressionStream === "undefined") {
      throw new Error("当前浏览器不支持本地Excel解析 (缺少DecompressionStream)");
    }
    const stream = new Blob([data]).stream().pipeThrough(new DecompressionStream("deflate-raw"));
    const arrayBuffer = await new Response(stream).arrayBuffer();
    return new Uint8Array(arrayBuffer);
  }

  async function decodeEntryText(buffer, entry) {
    const raw = readEntryRaw(buffer, entry);
    let result;
    if (entry.compression === 0) {
      result = raw;
    } else if (entry.compression === 8) {
      result = await inflateRaw(raw);
    } else {
      throw new Error("不支持的Excel压缩格式");
    }
    return TEXT_DECODER.decode(result);
  }

  function pickFirstWorksheet(entries) {
    const candidates = Object.keys(entries).filter((key) => key.startsWith("xl/worksheets/") && key.endsWith(".xml"));
    if (!candidates.length) {
      return null;
    }
    candidates.sort();
    return entries[candidates[0]];
  }

  async function readHeaderRowFromFile(file) {
    const buffer = await file.arrayBuffer();
    const entries = parseCentralDirectory(buffer);
    const sheetEntry = pickFirstWorksheet(entries);
    if (!sheetEntry) {
      throw new Error("找不到工作表数据，无法校验表头");
    }
    const sheetXml = await decodeEntryText(buffer, sheetEntry);
    let sharedStrings = [];
    if (entries["xl/sharedStrings.xml"]) {
      const sharedXml = await decodeEntryText(buffer, entries["xl/sharedStrings.xml"]);
      sharedStrings = parseSharedStrings(sharedXml);
    }
    const headers = parseHeaderRow(sheetXml, sharedStrings);
    if (!headers.length) {
      throw new Error("Excel表格为空");
    }
    return headers;
  }

  async function validateHeaders(file, expectedHeaders) {
    const headers = await readHeaderRowFromFile(file);
    const mismatches = [];
    expectedHeaders.forEach((title, idx) => {
      const actual = (headers[idx] || "").trim();
      if (actual !== title) {
        mismatches.push({ index: idx, expected: title, actual });
      }
    });

    if (mismatches.length) {
      const expectedCount = new Map();
      expectedHeaders.forEach((title) => {
        const key = String(title || "").trim();
        expectedCount.set(key, (expectedCount.get(key) || 0) + 1);
      });

      const actualCount = new Map();
      for (let i = 0; i < expectedHeaders.length; i += 1) {
        const key = String(headers[i] || "").trim();
        if (!key) {
          actualCount.clear();
          break;
        }
        actualCount.set(key, (actualCount.get(key) || 0) + 1);
      }

      let sameHeaderSet = actualCount.size === expectedCount.size;
      if (sameHeaderSet) {
        expectedCount.forEach((count, key) => {
          if ((actualCount.get(key) || 0) !== count) {
            sameHeaderSet = false;
          }
        });
      }
      if (sameHeaderSet) {
        return;
      }
    }

    if (mismatches.length) {
      const err = new Error("表头格式不正确，请下载最新模板填写");
      err.code = "header_mismatch";
      err.details = {
        expected: expectedHeaders,
        actual: headers,
        mismatches,
      };
      throw err;
    }
  }

  global.AssetXLSX = {
    validateHeaders,
    readHeaderRow: readHeaderRowFromFile,
  };
})(window);
