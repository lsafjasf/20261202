// Line-level LCS diff for comparing two rendered prompts.
// Returns rows: { type: "same"|"add"|"del", left, right, leftNo, rightNo }
function lineDiff(leftText, rightText) {
  const left = leftText.split("\n");
  const right = rightText.split("\n");
  const m = left.length;
  const n = right.length;

  const lcs = Array.from({ length: m + 1 }, () => new Array(n + 1).fill(0));
  for (let i = m - 1; i >= 0; i--) {
    for (let j = n - 1; j >= 0; j--) {
      lcs[i][j] = left[i] === right[j]
        ? lcs[i + 1][j + 1] + 1
        : Math.max(lcs[i + 1][j], lcs[i][j + 1]);
    }
  }

  const rows = [];
  let i = 0;
  let j = 0;
  while (i < m && j < n) {
    if (left[i] === right[j]) {
      rows.push({ type: "same", left: left[i], right: right[j], leftNo: i + 1, rightNo: j + 1 });
      i++;
      j++;
    } else if (lcs[i + 1][j] >= lcs[i][j + 1]) {
      rows.push({ type: "del", left: left[i], right: "", leftNo: i + 1, rightNo: "" });
      i++;
    } else {
      rows.push({ type: "add", left: "", right: right[j], leftNo: "", rightNo: j + 1 });
      j++;
    }
  }
  while (i < m) {
    rows.push({ type: "del", left: left[i], right: "", leftNo: i + 1, rightNo: "" });
    i++;
  }
  while (j < n) {
    rows.push({ type: "add", left: "", right: right[j], leftNo: "", rightNo: j + 1 });
    j++;
  }
  return rows;
}

function renderDiffTable(rows) {
  const table = document.createElement("table");
  for (const row of rows) {
    const tr = document.createElement("tr");

    const noLeft = document.createElement("td");
    noLeft.className = "diff-line-no";
    noLeft.textContent = row.leftNo;

    const cellLeft = document.createElement("td");
    cellLeft.textContent = row.left || "";

    const noRight = document.createElement("td");
    noRight.className = "diff-line-no";
    noRight.textContent = row.rightNo;

    const cellRight = document.createElement("td");
    cellRight.textContent = row.right || "";

    if (row.type === "del") cellLeft.classList.add("diff-del");
    if (row.type === "add") cellRight.classList.add("diff-add");

    tr.append(noLeft, cellLeft, noRight, cellRight);
    table.appendChild(tr);
  }
  return table;
}
