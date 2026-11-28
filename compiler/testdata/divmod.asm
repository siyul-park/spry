; O0
func __main__.<module>
@b0:
; divmod.py:0
0000:	global.get 0x0000
0003:	local.set 0x00
0005:	local.get 0x00
0007:	i32.eqz
0008:	br_if L0014
@b1:
0011:	br L0318
@b2:
L0014:
0014:	i32.const 0x00000000
0019:	i32.eqz
0020:	global.set 0x0000
0023:	const.get 0x0000
0026:	global.set 0x0001
0029:	const.get 0x0001
0032:	global.set 0x0002
; divmod.py:9
0035:	i64.const 0x0000000000000007
0044:	i64.const 0x0000000000000002
0053:	const.get 0x0002
0056:	call
0057:	local.set 0x01
0059:	i64.const 0x0000000000000007
0068:	i64.const 0x0000000000000002
0077:	const.get 0x0003
0080:	call
0081:	local.set 0x02
0083:	i64.const 0x0000000000000007
0092:	i64.const 0x0000000000000002
0101:	i64.div_s
0102:	local.set 0x06
0104:	i64.const 0x0000000000000007
0113:	i64.const 0x0000000000000002
0122:	i64.rem_s
0123:	local.set 0x05
0125:	local.get 0x06
0127:	i64.const 0x0000000000000001
0136:	i64.sub
0137:	local.get 0x06
0139:	local.get 0x05
0141:	i64.const 0x0000000000000000
0150:	i64.lt_s
0151:	select
0152:	local.set 0x03
0154:	i64.const 0x0000000000000002
0163:	i64.const 0x0000000000000040
0172:	const.get 0x0004
0175:	call
0176:	local.set 0x04
0178:	local.get 0x04
0180:	ref.test 0x0000
0183:	i32.eqz
0184:	br_if L0300
0187:	local.get 0x04
0189:	ref.cast 0x0000
0192:	i64.const 0x0000000000000003
0201:	i64.div_s
0202:	local.set 0x06
0204:	local.get 0x04
0206:	ref.cast 0x0000
0209:	i64.const 0x0000000000000003
0218:	i64.rem_s
0219:	local.set 0x05
0221:	local.get 0x06
0223:	i64.const 0x0000000000000001
0232:	i64.sub
0233:	local.get 0x06
0235:	local.get 0x05
0237:	i64.const 0x0000000000000000
0246:	i64.lt_s
0247:	select
L0248:
0248:	local.set 0x04
0250:	local.get 0x01
0252:	const.get 0x0005
0255:	call
0256:	const.get 0x0006
0259:	string.concat
0260:	local.get 0x02
0262:	const.get 0x0005
0265:	call
0266:	string.concat
0267:	const.get 0x0006
0270:	string.concat
0271:	local.get 0x03
0273:	const.get 0x0005
0276:	call
0277:	string.concat
0278:	const.get 0x0006
0281:	string.concat
0282:	local.get 0x04
0284:	const.get 0x0005
0287:	call
0288:	string.concat
0289:	const.get 0x0007
0292:	string.concat
0293:	const.get 0x0008
0296:	call
0297:	br L0318
L0300:
0300:	local.get 0x04
0302:	i64.const 0x0000000000000003
0311:	const.get 0x0009
0314:	call
0315:	br L0248
L0318:
0318:	nop

func __main__.fd
.local 0 a
.local 1 b
@b0:
; divmod.py:2
0000:	local.get 0x00
0002:	ref.test 0x0000
0005:	local.get 0x01
0007:	ref.test 0x0000
0010:	i32.and
0011:	i32.eqz
0012:	br_if L0120
0015:	local.get 0x01
0017:	ref.cast 0x0000
0020:	i64.const 0x0000000000000001
0029:	i64.add
0030:	i64.const 0x0000000000000001
0039:	i64.le_u
0040:	br_if L0120
0043:	local.get 0x00
0045:	ref.cast 0x0000
0048:	local.get 0x01
0050:	ref.cast 0x0000
0053:	i64.div_s
0054:	local.set 0x04
0056:	local.get 0x00
0058:	ref.cast 0x0000
0061:	local.get 0x01
0063:	ref.cast 0x0000
0066:	i64.rem_s
0067:	local.set 0x03
0069:	local.get 0x04
0071:	i64.const 0x0000000000000001
0080:	i64.sub
0081:	local.get 0x04
0083:	local.get 0x03
0085:	i64.const 0x0000000000000000
0094:	i64.ne
0095:	local.get 0x03
0097:	local.get 0x01
0099:	ref.cast 0x0000
0102:	i64.xor
0103:	i64.const 0x0000000000000000
0112:	i64.lt_s
0113:	i32.and
0114:	select
L0115:
0115:	local.set 0x02
0117:	local.get 0x02
0119:	return
L0120:
0120:	local.get 0x00
0122:	local.get 0x01
0124:	const.get 0x0009
0127:	call
0128:	br L0115

func __main__.md
.local 0 a
.local 1 b
@b0:
; divmod.py:6
0000:	local.get 0x00
0002:	ref.test 0x0000
0005:	i32.eqz
0006:	br_if L0058
0009:	local.get 0x00
0011:	ref.cast 0x0000
0014:	i64.const 0x0000000000000007
0023:	i64.rem_s
0024:	local.set 0x03
0026:	local.get 0x03
0028:	i64.const 0x0000000000000007
0037:	i64.add
0038:	local.get 0x03
0040:	local.get 0x03
0042:	i64.const 0x0000000000000000
0051:	i64.lt_s
0052:	select
L0053:
0053:	local.set 0x02
0055:	local.get 0x02
0057:	return
L0058:
0058:	local.get 0x00
0060:	i64.const 0x0000000000000007
0069:	const.get 0x000A
0072:	call
0073:	br L0053
; O2
func __main__.<module>
; divmod.py:0
0000:	global.get 0x0000
0003:	local.set 0x00
0005:	local.get 0x00
0007:	i32.eqz
0008:	br_if L0014
0011:	br L0299
L0014:
0014:	i32.const 0x00000000
0019:	i32.eqz
0020:	global.set 0x0000
0023:	const.get 0x0000
0026:	global.set 0x0001
0029:	const.get 0x0001
0032:	global.set 0x0002
; divmod.py:9
0035:	i64.const 0x0000000000000007
0044:	i64.const 0x0000000000000002
0053:	const.get 0x0002
0056:	call
0057:	local.set 0x01
0059:	i64.const 0x0000000000000007
0068:	i64.const 0x0000000000000002
0077:	const.get 0x0003
0080:	call
0081:	local.set 0x02
0083:	i32.const 0x00000007
0088:	i32.const 0x00000002
0093:	i32.rem_s
0094:	local.set 0x06
0096:	i32.const 0x00000007
0101:	i32.const 0x00000002
0106:	i32.div_s
0107:	local.set 0x07
0109:	local.get 0x07
0111:	i32.const 0x00000001
0116:	i32.sub
0117:	local.get 0x07
0119:	local.get 0x06
0121:	i32.const 0x00000000
0126:	i32.lt_s
0127:	select
0128:	local.set 0x03
0130:	i64.const 0x0000000000000002
0139:	i64.const 0x0000000000000040
0148:	const.get 0x0004
0151:	call
0152:	local.set 0x04
0154:	local.get 0x04
0156:	ref.test 0x0000
0159:	i32.eqz
0160:	br_if L0281
0163:	local.get 0x04
0165:	ref.cast 0x0000
0168:	i64.const 0x0000000000000003
0177:	i64.div_s
0178:	local.set 0x09
0180:	local.get 0x04
0182:	ref.cast 0x0000
0185:	i64.const 0x0000000000000003
0194:	i64.rem_s
0195:	local.set 0x08
0197:	local.get 0x09
0199:	i64.const 0x0000000000000001
0208:	i64.sub
0209:	local.get 0x09
0211:	local.get 0x08
0213:	i64.const 0x0000000000000000
0222:	i64.lt_s
0223:	select
L0224:
0224:	local.set 0x04
; divmod.py:0
0226:	local.get 0x03
0228:	i32.to_i64_s
0229:	local.set 0x05
; divmod.py:9
0231:	local.get 0x01
0233:	const.get 0x0005
0236:	call
0237:	const.get 0x0006
0240:	string.concat
0241:	local.get 0x02
0243:	const.get 0x0005
0246:	call
0247:	string.concat
0248:	const.get 0x0006
0251:	string.concat
0252:	local.get 0x05
0254:	const.get 0x0005
0257:	call
0258:	string.concat
0259:	const.get 0x0006
0262:	string.concat
0263:	local.get 0x04
0265:	const.get 0x0005
0268:	call
0269:	string.concat
0270:	const.get 0x0007
0273:	string.concat
0274:	const.get 0x0008
0277:	call
0278:	br L0299
L0281:
0281:	local.get 0x04
0283:	i64.const 0x0000000000000003
0292:	const.get 0x0009
0295:	call
0296:	br L0224
L0299:
0299:	nop

func __main__.fd
; divmod.py:2
0000:	local.get 0x00
0002:	ref.test 0x0000
0005:	local.get 0x01
0007:	ref.test 0x0000
0010:	i32.and
0011:	i32.eqz
0012:	br_if L0120
0015:	local.get 0x01
0017:	ref.cast 0x0000
0020:	i64.const 0x0000000000000001
0029:	i64.add
0030:	i64.const 0x0000000000000001
0039:	i64.le_u
0040:	br_if L0120
0043:	local.get 0x00
0045:	ref.cast 0x0000
0048:	local.get 0x01
0050:	ref.cast 0x0000
0053:	i64.div_s
0054:	local.set 0x04
0056:	local.get 0x00
0058:	ref.cast 0x0000
0061:	local.get 0x01
0063:	ref.cast 0x0000
0066:	i64.rem_s
0067:	local.set 0x03
0069:	local.get 0x04
0071:	i64.const 0x0000000000000001
0080:	i64.sub
0081:	local.get 0x04
0083:	local.get 0x03
0085:	i64.const 0x0000000000000000
0094:	i64.ne
0095:	local.get 0x03
0097:	local.get 0x01
0099:	ref.cast 0x0000
0102:	i64.xor
0103:	i64.const 0x0000000000000000
0112:	i64.lt_s
0113:	i32.and
0114:	select
L0115:
0115:	local.set 0x02
0117:	local.get 0x02
0119:	return
L0120:
0120:	local.get 0x00
0122:	local.get 0x01
0124:	const.get 0x0009
0127:	call
0128:	br L0115

func __main__.md
; divmod.py:6
0000:	local.get 0x00
0002:	ref.test 0x0000
0005:	i32.eqz
0006:	br_if L0058
0009:	local.get 0x00
0011:	ref.cast 0x0000
0014:	i64.const 0x0000000000000007
0023:	i64.rem_s
0024:	local.set 0x03
0026:	local.get 0x03
0028:	i64.const 0x0000000000000007
0037:	i64.add
0038:	local.get 0x03
0040:	local.get 0x03
0042:	i64.const 0x0000000000000000
0051:	i64.lt_s
0052:	select
L0053:
0053:	local.set 0x02
0055:	local.get 0x02
0057:	return
L0058:
0058:	local.get 0x00
0060:	i64.const 0x0000000000000007
0069:	const.get 0x000A
0072:	call
0073:	br L0053
