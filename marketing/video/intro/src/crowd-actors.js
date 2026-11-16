// Traced against the source painting. Held cards share the forearm transform.
const point = ([x, y]) => [x * 1200 / 1536, y * 800 / 1024];
const layer = (outline) => ({ clip: outline.map(point) });
const source = 'art/crowd-pilot-cap-clean.png';

function arm(id, { shoulder, elbow, upper, lower, frequency, phase, amplitude }) {
  return {
    id, frequency, phase, amplitude, asset: source,
    frame: { x: 0, y: 0, w: 1200, h: 800 },
    spine: point(shoulder), shoulder: point(shoulder), elbow: point(elbow),
    upperArm: layer(upper), forearm: layer(lower),
  };
}

export const crowdActors = [
  arm('left-card', {
    shoulder: [137, 650], elbow: [169, 548], frequency: 0.39, phase: 2.3, amplitude: 0.75,
    upper: [[145, 531], [201, 541], [182, 622], [167, 669], [136, 670], [111, 650]],
    lower: [[141, 369], [307, 338], [332, 338], [344, 355], [355, 446], [350, 459],
      [243, 479], [240, 519], [218, 536], [200, 555], [181, 568], [150, 554], [164, 504],
      [160, 480], [142, 394]],
  }),
  arm('right-card', {
    shoulder: [1324, 898], elbow: [1233, 772], frequency: 0.47, phase: 4.7, amplitude: 0.77,
    upper: [[1191, 752], [1257, 740], [1281, 813], [1309, 858], [1351, 884], [1374, 926],
      [1332, 944], [1287, 917], [1246, 859], [1212, 810]],
    lower: [[1228, 398], [1392, 360], [1415, 363], [1424, 398], [1441, 463], [1433, 477],
      [1340, 505], [1342, 548], [1315, 590], [1280, 746], [1259, 791], [1224, 797], [1190, 780],
      [1197, 749], [1233, 650], [1269, 579], [1262, 522], [1244, 516], [1234, 490]],
  }),
  arm('left-palm', {
    shoulder: [8, 493], elbow: [32, 400], frequency: 0.43, phase: 1.2, amplitude: 0.8,
    upper: [[0, 397], [36, 376], [48, 417], [32, 478], [13, 522], [0, 515]],
    lower: [[0, 400], [30, 342], [53, 293], [50, 272], [60, 247], [70, 253],
      [75, 230], [88, 225], [114, 227], [125, 236], [125, 261], [112, 283], [132, 279],
      [141, 290], [130, 307], [96, 328], [82, 366], [49, 430], [8, 430]],
  }),
  arm('right-palm', {
    shoulder: [1535, 473], elbow: [1516, 412], frequency: 0.34, phase: 3.9, amplitude: 0.8,
    upper: [[1501, 405], [1536, 394], [1536, 490], [1518, 478]],
    lower: [[1456, 367], [1466, 362], [1478, 368], [1469, 343], [1471, 321], [1490, 321],
      [1511, 327], [1521, 342], [1522, 368], [1536, 389], [1536, 435], [1504, 433],
      [1490, 408], [1470, 388]],
  }),
  arm('low-palm', {
    shoulder: [1164, 1007], elbow: [1172, 937], frequency: 0.58, phase: 5.9, amplitude: 0.55,
    upper: [[1148, 917], [1206, 923], [1209, 980], [1188, 1024], [1141, 1024]],
    lower: [[1113, 787], [1153, 783], [1179, 809], [1190, 809], [1208, 829], [1213, 875],
      [1203, 904], [1210, 948], [1170, 957], [1146, 934], [1150, 914], [1129, 878], [1114, 835]],
  }),
];

function person(id, neck, phase, path) {
  const pivot = point(neck);
  return {
    id, phase, frequency: 0.32, amplitude: 1.4, asset: source,
    frame: { x: 0, y: 0, w: 1200, h: 800 },
    spine: pivot, shoulder: pivot, elbow: pivot, neck: pivot,
    head: { path, transform: 'scale(.78125)' },
  };
}

export const crowdHeads = [
  person('left-head', [124, 885], 1.7,
    'M0 660 Q16 656 19 644 Q31 624 54 631 Q68 609 88 614 Q120 611 129 654 Q179 666 191 700 L219 709 Q225 714 216 729 L229 746 Q240 756 228 769 L232 784 Q245 809 196 822 Q188 838 179 871 L176 900 Q146 905 97 912 L83 876 Q53 898 20 866 L0 857 Z'),
  person('right-head', [1380, 884], 4.1,
    'M1353 897 L1340 856 Q1333 836 1311 831 Q1279 822 1294 790 L1296 764 Q1297 745 1317 732 Q1318 697 1345 685 Q1371 670 1412 680 Q1418 648 1449 643 Q1490 638 1509 667 Q1534 707 1504 745 L1489 757 Q1513 792 1490 818 Q1483 832 1462 847 L1454 850 Q1474 806 1454 787 Q1472 816 1447 838 L1411 844 L1417 887 L1413 906 L1350 905 Z'),
];
