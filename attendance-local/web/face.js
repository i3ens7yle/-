/* จดจำใบหน้า (ทำงานในเครื่อง ไม่ส่งรูปออกนอกร้าน) — ใช้ face-api (MIT) */
(function (g) {
  'use strict';
  var ready = null;
  var MATCH = 0.5;        // ระยะห่างใบหน้า: น้อยกว่านี้ถือว่าเป็นคนเดียวกัน (ยิ่งน้อยยิ่งเข้มงวด)
  var MIN_FACE = 0.13;    // ใบหน้าต้องกว้างอย่างน้อย 13% ของภาพ (ต้องเดินเข้ามาใกล้กล้อง)

  function init() {
    if (ready) return ready;
    var api = g.faceapi;
    if (!api) return Promise.reject(new Error('โหลดระบบจดจำใบหน้าไม่ได้'));
    ready = api.tf.setBackend('webgl').catch(function () { return false; }).then(function (ok) {
      if (!ok) return api.tf.setBackend('cpu');
    }).then(function () { return api.tf.ready(); }).then(function () {
      return Promise.all([
        api.nets.tinyFaceDetector.loadFromUri('/static/face'),
        api.nets.faceLandmark68TinyNet.loadFromUri('/static/face'),
        api.nets.faceRecognitionNet.loadFromUri('/static/face')
      ]);
    });
    return ready;
  }

  // หาใบหน้าที่ใหญ่ที่สุดในภาพ คืน {box, descriptor(Array 128), big(bool)} หรือ null
  function detect(input, size, minScore) {
    var api = g.faceapi;
    var opts = new api.TinyFaceDetectorOptions({ inputSize: size || 416, scoreThreshold: minScore || 0.45 });
    return api.detectAllFaces(input, opts).withFaceLandmarks(true).withFaceDescriptors().then(function (list) {
      if (!list.length) return null;
      list.sort(function (a, b) { return b.detection.box.area - a.detection.box.area; });
      var d = list[0], w = input.videoWidth || input.naturalWidth || input.width;
      return {
        box: d.detection.box,
        descriptor: Array.prototype.slice.call(d.descriptor),
        big: d.detection.box.width >= w * MIN_FACE,
        count: list.length
      };
    });
  }

  // รูปจากไฟล์ (เช่นรูปติดบัตรที่หน้าชิดขอบ): ถ้าไม่เจอหน้า ให้เติมขอบรอบรูปแล้วหาใหม่
  function detectPhoto(img) {
    return detect(img, 608, 0.4).then(function (r) {
      if (r) return r;
      var c = document.createElement('canvas');
      c.width = img.naturalWidth * 2; c.height = img.naturalHeight * 2;
      var ctx = c.getContext('2d');
      ctx.fillStyle = '#808080'; ctx.fillRect(0, 0, c.width, c.height);
      ctx.drawImage(img, img.naturalWidth / 2, img.naturalHeight / 2);
      return detect(c, 608, 0.4);
    });
  }

  function dist(a, b) {
    var s = 0;
    for (var i = 0; i < a.length; i++) { var x = a[i] - b[i]; s += x * x; }
    return Math.sqrt(s);
  }

  // gallery: [{empId, name, descriptors:[[...]]}] → {empId, name, distance, known}
  function match(desc, gallery) {
    var best = null;
    gallery.forEach(function (p) {
      p.descriptors.forEach(function (d) {
        var x = dist(desc, d);
        if (!best || x < best.distance) best = { empId: p.empId, name: p.name, distance: x };
      });
    });
    if (best) best.known = best.distance < MATCH;
    return best;
  }

  g.Face = { init: init, detect: detect, detectPhoto: detectPhoto, match: match, dist: dist, MATCH: MATCH };
})(window);
