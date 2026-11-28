; O0
func __main__.<module>
@b0:
; lists.py:0
0000:	global.get 0x0000
0003:	local.set 0x00
0005:	local.get 0x00
0007:	i32.eqz
0008:	br_if L0014
@b1:
0011:	br L0281
@b2:
L0014:
0014:	i32.const 0x00000000
0019:	i32.eqz
0020:	global.set 0x0000
0023:	const.get 0x0000
0026:	global.set 0x0001
0029:	const.get 0x0001
0032:	global.set 0x0002
; lists.py:24
0035:	i64.const 0x0000000000000001
0044:	i64.const 0x0000000000000002
0053:	i64.const 0x0000000000000003
0062:	i32.const 0x00000003
0067:	array.new 0x0000
0070:	local.set 0x01
0072:	local.get 0x01
0074:	const.get 0x0002
0077:	call
0078:	local.set 0x02
0080:	f64.const 0x3FF8000000000000
0089:	f64.const 0x4000000000000000
0098:	i32.const 0x00000002
0103:	array.new 0x0001
0106:	local.set 0x03
0108:	local.get 0x03
0110:	const.get 0x0003
0113:	call
0114:	local.set 0x04
0116:	f64.const 0x3FE0000000000000
0125:	f64.const 0x3FF8000000000000
0134:	i32.const 0x00000002
0139:	array.new 0x0001
0142:	local.set 0x03
0144:	i64.const 0x0000000000000000
0153:	i64.const 0x0000000000000001
0162:	i64.sub_ovf_s
0163:	br_if L0264
L0166:
0166:	local.set 0x05
0168:	local.get 0x03
0170:	local.get 0x05
0172:	const.get 0x0004
0175:	call
0176:	local.set 0x06
0178:	i64.const 0x0000000000000004
0187:	i64.const 0x0000000000000005
0196:	i32.const 0x00000002
0201:	array.new 0x0000
0204:	local.set 0x01
0206:	local.get 0x01
0208:	const.get 0x0005
0211:	call
0212:	local.set 0x05
0214:	local.get 0x02
0216:	const.get 0x0006
0219:	call
0220:	const.get 0x0007
0223:	string.concat
0224:	local.get 0x04
0226:	const.get 0x0008
0229:	call
0230:	string.concat
0231:	const.get 0x0007
0234:	string.concat
0235:	local.get 0x06
0237:	const.get 0x0008
0240:	call
0241:	string.concat
0242:	const.get 0x0007
0245:	string.concat
0246:	local.get 0x05
0248:	const.get 0x0006
0251:	call
0252:	string.concat
0253:	const.get 0x0009
0256:	string.concat
0257:	const.get 0x000A
0260:	call
0261:	br L0281
L0264:
0264:	drop
0265:	i64.const 0x0000000000000001
0274:	const.get 0x000B
0277:	call
0278:	br L0166
L0281:
0281:	nop

func __main__.total
.local 0 xs
.local 3 t
.local 4 x
.local 4 t
@b0:
; lists.py:3
0000:	i32.const 0xFFFFFFFF
0005:	local.set 0x02
0007:	local.get 0x00
0009:	local.set 0x01
0011:	i64.const 0x0000000000000000
0020:	local.set 0x03
@b1:
L0022:
0022:	local.get 0x02
0024:	i32.const 0x00000001
0029:	i32.add
0030:	local.tee 0x02
0032:	local.get 0x01
0034:	array.len
0035:	i32.lt_s
0036:	i32.eqz
0037:	br_if L0085
@b2:
0040:	local.get 0x01
0042:	local.get 0x02
0044:	array.get
0045:	local.set 0x04
; lists.py:4
0047:	local.get 0x03
0049:	ref.test 0x0002
0052:	local.get 0x04
0054:	ref.test 0x0002
0057:	i32.and
0058:	i32.eqz
0059:	br_if L0089
0062:	local.get 0x03
0064:	ref.cast 0x0002
0067:	local.get 0x04
0069:	ref.cast 0x0002
0072:	i64.add_ovf_s
0073:	br_if L0088
L0076:
0076:	local.set 0x04
0078:	local.get 0x04
0080:	local.set 0x03
0082:	br L0022
@b3:
@b4:
L0085:
; lists.py:5
0085:	local.get 0x03
0087:	return
L0088:
; lists.py:4
0088:	drop
L0089:
0089:	local.get 0x03
0091:	local.get 0x04
0093:	const.get 0x000C
0096:	call
0097:	br L0076

func __main__.mean_sq
.local 0 xs
.local 3 s
.local 4 x
@b0:
; lists.py:10
0000:	i32.const 0xFFFFFFFF
0005:	local.set 0x02
0007:	local.get 0x00
0009:	local.set 0x01
0011:	f64.const 0x0000000000000000
0020:	local.set 0x03
@b1:
L0022:
0022:	local.get 0x02
0024:	i32.const 0x00000001
0029:	i32.add
0030:	local.tee 0x02
0032:	local.get 0x01
0034:	array.len
0035:	i32.lt_s
0036:	i32.eqz
0037:	br_if L0060
@b2:
0040:	local.get 0x01
0042:	local.get 0x02
0044:	array.get
0045:	local.set 0x04
; lists.py:11
0047:	local.get 0x03
0049:	local.get 0x04
0051:	local.get 0x04
0053:	f64.mul
0054:	f64.add
0055:	local.set 0x03
0057:	br L0022
@b3:
@b4:
L0060:
; lists.py:12
0060:	local.get 0x03
0062:	return

func __main__.pick
.local 0 xs
.local 1 i
@b0:
; lists.py:16
0000:	local.get 0x00
0002:	local.get 0x01
0004:	ref.test 0x0002
0007:	i32.eqz
0008:	br_if L0098
0011:	local.get 0x01
0013:	ref.cast 0x0002
0016:	local.set 0x03
0018:	i64.const 0x000000007FFFFFFF
0027:	local.get 0x03
0029:	local.get 0x03
0031:	i64.const 0x000000007FFFFFFF
0040:	i64.gt_s
0041:	select
0042:	local.set 0x03
0044:	i64.const 0xFFFFFFFF80000000
0053:	local.get 0x03
0055:	local.get 0x03
0057:	i64.const 0xFFFFFFFF80000000
0066:	i64.lt_s
0067:	select
0068:	local.set 0x03
0070:	local.get 0x03
0072:	i64.to_i32
L0073:
0073:	local.set 0x04
0075:	local.get 0x04
0077:	local.get 0x00
0079:	array.len
0080:	i32.add
0081:	local.get 0x04
0083:	local.get 0x04
0085:	i32.const 0x00000000
0090:	i32.lt_s
0091:	select
0092:	array.get
0093:	local.set 0x02
0095:	local.get 0x02
0097:	return
L0098:
0098:	local.get 0x01
0100:	const.get 0x000D
0103:	call
0104:	ref.cast 0x0002
0107:	local.set 0x03
0109:	i64.const 0x000000007FFFFFFF
0118:	local.get 0x03
0120:	local.get 0x03
0122:	i64.const 0x000000007FFFFFFF
0131:	i64.gt_s
0132:	select
0133:	local.set 0x03
0135:	i64.const 0xFFFFFFFF80000000
0144:	local.get 0x03
0146:	local.get 0x03
0148:	i64.const 0xFFFFFFFF80000000
0157:	i64.lt_s
0158:	select
0159:	local.set 0x03
0161:	local.get 0x03
0163:	i64.to_i32
0164:	br L0073

func __main__.first_two
.local 0 xs
.local 1 a
.local 2 b
@b0:
; lists.py:20
0000:	local.get 0x00
0002:	array.len
0003:	i32.const 0x00000002
0008:	i32.ne
0009:	br_if L0066
0012:	local.get 0x00
0014:	i32.const 0x00000000
0019:	array.get
0020:	local.set 0x01
0022:	local.get 0x00
0024:	i32.const 0x00000001
0029:	array.get
0030:	local.set 0x02
; lists.py:21
0032:	local.get 0x01
0034:	ref.test 0x0002
0037:	local.get 0x02
0039:	ref.test 0x0002
0042:	i32.and
0043:	i32.eqz
0044:	br_if L0083
0047:	local.get 0x01
0049:	ref.cast 0x0002
0052:	local.get 0x02
0054:	ref.cast 0x0002
0057:	i64.add_ovf_s
0058:	br_if L0082
L0061:
0061:	local.set 0x02
0063:	local.get 0x02
0065:	return
L0066:
; lists.py:20
0066:	local.get 0x00
0068:	i64.const 0x0000000000000002
0077:	const.get 0x000E
0080:	call
0081:	unreachable
L0082:
; lists.py:21
0082:	drop
L0083:
0083:	local.get 0x01
0085:	local.get 0x02
0087:	const.get 0x000C
0090:	call
0091:	br L0061
; O2
func __main__.<module>
; lists.py:0
0000:	global.get 0x0000
0003:	local.set 0x00
0005:	local.get 0x00
0007:	i32.eqz
0008:	br_if L0014
0011:	br L0258
L0014:
0014:	i32.const 0x00000000
0019:	i32.eqz
0020:	global.set 0x0000
0023:	const.get 0x0000
0026:	global.set 0x0001
0029:	const.get 0x0001
0032:	global.set 0x0002
; lists.py:24
0035:	i64.const 0x0000000000000001
0044:	i64.const 0x0000000000000002
0053:	i64.const 0x0000000000000003
0062:	i32.const 0x00000003
0067:	array.new 0x0000
0070:	local.set 0x01
0072:	local.get 0x01
0074:	const.get 0x0002
0077:	call
0078:	local.set 0x02
0080:	f64.const 0x3FF8000000000000
0089:	f64.const 0x4000000000000000
0098:	i32.const 0x00000002
0103:	array.new 0x0001
0106:	local.set 0x03
0108:	local.get 0x03
0110:	const.get 0x0003
0113:	call
0114:	local.set 0x04
0116:	f64.const 0x3FE0000000000000
0125:	f64.const 0x3FF8000000000000
0134:	i32.const 0x00000002
0139:	array.new 0x0001
0142:	local.set 0x03
0144:	i32.const 0x00000000
0149:	i32.const 0x00000001
0154:	i32.sub
0155:	local.set 0x05
; lists.py:0
0157:	local.get 0x05
0159:	i32.to_i64_s
0160:	local.set 0x06
; lists.py:24
0162:	local.get 0x03
0164:	local.get 0x06
0166:	const.get 0x0004
0169:	call
0170:	local.set 0x07
0172:	i64.const 0x0000000000000004
0181:	i64.const 0x0000000000000005
0190:	i32.const 0x00000002
0195:	array.new 0x0000
0198:	local.set 0x01
0200:	local.get 0x01
0202:	const.get 0x0005
0205:	call
0206:	local.set 0x06
0208:	local.get 0x02
0210:	const.get 0x0006
0213:	call
0214:	const.get 0x0007
0217:	string.concat
0218:	local.get 0x04
0220:	const.get 0x0008
0223:	call
0224:	string.concat
0225:	const.get 0x0007
0228:	string.concat
0229:	local.get 0x07
0231:	const.get 0x0008
0234:	call
0235:	string.concat
0236:	const.get 0x0007
0239:	string.concat
0240:	local.get 0x06
0242:	const.get 0x0006
0245:	call
0246:	string.concat
0247:	const.get 0x0009
0250:	string.concat
0251:	const.get 0x000A
0254:	call
0255:	br L0258
L0258:
0258:	nop

func __main__.total
; lists.py:3
0000:	i32.const 0xFFFFFFFF
0005:	local.set 0x02
0007:	local.get 0x00
0009:	local.set 0x01
0011:	i64.const 0x0000000000000000
0020:	local.set 0x03
L0022:
0022:	local.get 0x02
0024:	i32.const 0x00000001
0029:	i32.add
0030:	local.tee 0x02
0032:	local.get 0x01
0034:	array.len
0035:	i32.lt_s
0036:	i32.eqz
0037:	br_if L0085
0040:	local.get 0x01
0042:	local.get 0x02
0044:	array.get
0045:	local.set 0x04
; lists.py:4
0047:	local.get 0x03
0049:	ref.test 0x0002
0052:	local.get 0x04
0054:	ref.test 0x0002
0057:	i32.and
0058:	i32.eqz
0059:	br_if L0089
0062:	local.get 0x03
0064:	ref.cast 0x0002
0067:	local.get 0x04
0069:	ref.cast 0x0002
0072:	i64.add_ovf_s
0073:	br_if L0088
L0076:
0076:	local.set 0x04
0078:	local.get 0x04
0080:	local.set 0x03
0082:	br L0022
L0085:
; lists.py:5
0085:	local.get 0x03
0087:	return
L0088:
; lists.py:4
0088:	drop
L0089:
0089:	local.get 0x03
0091:	local.get 0x04
0093:	const.get 0x000B
0096:	call
0097:	br L0076

func __main__.mean_sq
; lists.py:10
0000:	i32.const 0xFFFFFFFF
0005:	local.set 0x02
0007:	local.get 0x00
0009:	local.set 0x01
0011:	f64.const 0x0000000000000000
0020:	local.set 0x03
L0022:
0022:	local.get 0x02
0024:	i32.const 0x00000001
0029:	i32.add
0030:	dup
0031:	local.set 0x02
0033:	local.get 0x01
0035:	array.len
0036:	i32.lt_s
0037:	const.get 0x000E
0040:	i32.eq
0041:	br_if L0064
0044:	local.get 0x01
0046:	local.get 0x02
0048:	array.get
0049:	local.set 0x04
; lists.py:11
0051:	local.get 0x03
0053:	local.get 0x04
0055:	local.get 0x04
0057:	f64.mul
0058:	f64.add
0059:	local.set 0x03
0061:	br L0022
L0064:
; lists.py:12
0064:	local.get 0x03
0066:	return

func __main__.pick
; lists.py:16
0000:	local.get 0x00
0002:	local.get 0x01
0004:	ref.test 0x0002
0007:	i32.eqz
0008:	br_if L0098
0011:	local.get 0x01
0013:	ref.cast 0x0002
0016:	local.set 0x03
0018:	i64.const 0x000000007FFFFFFF
0027:	local.get 0x03
0029:	local.get 0x03
0031:	i64.const 0x000000007FFFFFFF
0040:	i64.gt_s
0041:	select
0042:	local.set 0x03
0044:	i64.const 0xFFFFFFFF80000000
0053:	local.get 0x03
0055:	local.get 0x03
0057:	i64.const 0xFFFFFFFF80000000
0066:	i64.lt_s
0067:	select
0068:	local.set 0x03
0070:	local.get 0x03
0072:	i64.to_i32
L0073:
0073:	local.set 0x04
0075:	local.get 0x04
0077:	local.get 0x00
0079:	array.len
0080:	i32.add
0081:	local.get 0x04
0083:	local.get 0x04
0085:	i32.const 0x00000000
0090:	i32.lt_s
0091:	select
0092:	array.get
0093:	local.set 0x02
0095:	local.get 0x02
0097:	return
L0098:
0098:	local.get 0x01
0100:	const.get 0x000C
0103:	call
0104:	ref.cast 0x0002
0107:	local.set 0x03
0109:	i64.const 0x000000007FFFFFFF
0118:	local.get 0x03
0120:	local.get 0x03
0122:	i64.const 0x000000007FFFFFFF
0131:	i64.gt_s
0132:	select
0133:	local.set 0x03
0135:	i64.const 0xFFFFFFFF80000000
0144:	local.get 0x03
0146:	local.get 0x03
0148:	i64.const 0xFFFFFFFF80000000
0157:	i64.lt_s
0158:	select
0159:	local.set 0x03
0161:	local.get 0x03
0163:	i64.to_i32
0164:	br L0073

func __main__.first_two
; lists.py:20
0000:	local.get 0x00
0002:	array.len
0003:	i32.const 0x00000002
0008:	i32.ne
0009:	br_if L0066
0012:	local.get 0x00
0014:	i32.const 0x00000000
0019:	array.get
0020:	local.set 0x01
0022:	local.get 0x00
0024:	i32.const 0x00000001
0029:	array.get
0030:	local.set 0x02
; lists.py:21
0032:	local.get 0x01
0034:	ref.test 0x0002
0037:	local.get 0x02
0039:	ref.test 0x0002
0042:	i32.and
0043:	i32.eqz
0044:	br_if L0083
0047:	local.get 0x01
0049:	ref.cast 0x0002
0052:	local.get 0x02
0054:	ref.cast 0x0002
0057:	i64.add_ovf_s
0058:	br_if L0082
L0061:
0061:	local.set 0x02
0063:	local.get 0x02
0065:	return
L0066:
; lists.py:20
0066:	local.get 0x00
0068:	i64.const 0x0000000000000002
0077:	const.get 0x000D
0080:	call
0081:	unreachable
L0082:
; lists.py:21
0082:	drop
L0083:
0083:	local.get 0x01
0085:	local.get 0x02
0087:	const.get 0x000B
0090:	call
0091:	br L0061
