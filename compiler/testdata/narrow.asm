; O0
func __main__.<module>
@b0:
; narrow.py:0
0000:	global.get 0x0000
0003:	local.set 0x00
0005:	local.get 0x00
0007:	i32.eqz
0008:	br_if L0014
@b1:
0011:	br L0118
@b2:
L0014:
0014:	i32.const 0x00000000
0019:	i32.eqz
0020:	global.set 0x0000
0023:	const.get 0x0000
0026:	global.set 0x0001
0029:	const.get 0x0001
0032:	global.set 0x0002
; narrow.py:29
0035:	const.get 0x0002
0038:	call
0039:	local.set 0x01
0041:	const.get 0x0003
0044:	call
0045:	local.set 0x02
0047:	i64.const 0x0000000000000005
0056:	const.get 0x0004
0059:	call
0060:	local.set 0x03
0062:	const.get 0x0005
0065:	call
0066:	local.set 0x04
0068:	local.get 0x01
0070:	const.get 0x0006
0073:	call
0074:	const.get 0x0007
0077:	string.concat
0078:	local.get 0x02
0080:	const.get 0x0006
0083:	call
0084:	string.concat
0085:	const.get 0x0007
0088:	string.concat
0089:	local.get 0x03
0091:	const.get 0x0006
0094:	call
0095:	string.concat
0096:	const.get 0x0007
0099:	string.concat
0100:	local.get 0x04
0102:	const.get 0x0006
0105:	call
0106:	string.concat
0107:	const.get 0x0008
0110:	string.concat
0111:	const.get 0x0009
0114:	call
0115:	br L0118
L0118:
0118:	nop

func __main__.count
.local 0 i
.local 1 s
.local 2 s
@b0:
; narrow.py:3
0000:	i64.const 0x0000000000000000
0009:	i64.const 0x0000000000000000
0018:	local.set 0x01
0020:	local.set 0x00
@b1:
L0022:
0022:	local.get 0x00
0024:	ref.test 0x0000
0027:	i32.eqz
0028:	br_if L0120
0031:	local.get 0x00
0033:	ref.cast 0x0000
0036:	i64.const 0x000000000000000A
0045:	i64.lt_s
L0046:
0046:	i32.eqz
0047:	br_if L0117
@b2:
; narrow.py:4
0050:	local.get 0x01
0052:	ref.test 0x0000
0055:	local.get 0x00
0057:	ref.test 0x0000
0060:	i32.and
0061:	i32.eqz
0062:	br_if L0139
0065:	local.get 0x01
0067:	ref.cast 0x0000
0070:	local.get 0x00
0072:	ref.cast 0x0000
0075:	i64.add_ovf_s
0076:	br_if L0138
L0079:
0079:	local.set 0x02
@b3:
0081:	local.get 0x00
0083:	ref.test 0x0000
0086:	i32.eqz
0087:	br_if L0151
0090:	local.get 0x00
0092:	ref.cast 0x0000
0095:	i64.const 0x0000000000000001
0104:	i64.add_ovf_s
0105:	br_if L0150
L0108:
0108:	local.set 0x00
0110:	local.get 0x02
0112:	local.set 0x01
0114:	br L0022
@b4:
@b5:
L0117:
; narrow.py:5
0117:	local.get 0x01
0119:	return
L0120:
; narrow.py:3
0120:	local.get 0x00
0122:	i64.const 0x000000000000000A
0131:	const.get 0x000A
0134:	call
0135:	br L0046
L0138:
; narrow.py:4
0138:	drop
L0139:
0139:	local.get 0x01
0141:	local.get 0x00
0143:	const.get 0x000B
0146:	call
0147:	br L0079
L0150:
0150:	drop
L0151:
0151:	local.get 0x00
0153:	i64.const 0x0000000000000001
0162:	const.get 0x000B
0165:	call
0166:	br L0108

func __main__.last
.local 0 i
.local 1 x
.local 2 x
@b0:
; narrow.py:10
0000:	i64.const 0x0000000000000000
0009:	i64.const 0x0000000000000000
0018:	local.set 0x01
0020:	local.set 0x00
@b1:
L0022:
0022:	local.get 0x00
0024:	ref.test 0x0000
0027:	i32.eqz
0028:	br_if L0149
0031:	local.get 0x00
0033:	ref.cast 0x0000
0036:	i64.const 0x000000000000000A
0045:	i64.lt_s
L0046:
0046:	i32.eqz
0047:	br_if L0146
@b2:
; narrow.py:11
0050:	local.get 0x00
0052:	ref.test 0x0000
0055:	local.get 0x00
0057:	ref.test 0x0000
0060:	i32.and
0061:	i32.eqz
0062:	br_if L0168
0065:	local.get 0x00
0067:	ref.cast 0x0000
0070:	local.get 0x00
0072:	ref.cast 0x0000
0075:	i64.mul_ovf_s
0076:	br_if L0167
L0079:
0079:	local.set 0x02
0081:	local.get 0x02
0083:	ref.test 0x0000
0086:	i32.eqz
0087:	br_if L0180
0090:	local.get 0x02
0092:	ref.cast 0x0000
0095:	i64.const 0x0000000000000003
0104:	i64.add_ovf_s
0105:	br_if L0179
L0108:
0108:	local.set 0x02
@b3:
0110:	local.get 0x00
0112:	ref.test 0x0000
0115:	i32.eqz
0116:	br_if L0199
0119:	local.get 0x00
0121:	ref.cast 0x0000
0124:	i64.const 0x0000000000000001
0133:	i64.add_ovf_s
0134:	br_if L0198
L0137:
0137:	local.set 0x00
0139:	local.get 0x02
0141:	local.set 0x01
0143:	br L0022
@b4:
@b5:
L0146:
; narrow.py:12
0146:	local.get 0x01
0148:	return
L0149:
; narrow.py:10
0149:	local.get 0x00
0151:	i64.const 0x000000000000000A
0160:	const.get 0x000A
0163:	call
0164:	br L0046
L0167:
; narrow.py:11
0167:	drop
L0168:
0168:	local.get 0x00
0170:	local.get 0x00
0172:	const.get 0x000C
0175:	call
0176:	br L0079
L0179:
0179:	drop
L0180:
0180:	local.get 0x02
0182:	i64.const 0x0000000000000003
0191:	const.get 0x000B
0194:	call
0195:	br L0108
L0198:
0198:	drop
L0199:
0199:	local.get 0x00
0201:	i64.const 0x0000000000000001
0210:	const.get 0x000B
0213:	call
0214:	br L0137

func __main__.index
.local 0 n
.local 1 i
.local 2 s
.local 3 s
@b0:
; narrow.py:17
0000:	i64.const 0x0000000000000000
0009:	i64.const 0x0000000000000000
0018:	local.set 0x02
0020:	local.set 0x01
@b1:
L0022:
0022:	local.get 0x01
0024:	ref.test 0x0000
0027:	local.get 0x00
0029:	ref.test 0x0000
0032:	i32.and
0033:	i32.eqz
0034:	br_if L0122
0037:	local.get 0x01
0039:	ref.cast 0x0000
0042:	local.get 0x00
0044:	ref.cast 0x0000
0047:	i64.lt_s
L0048:
0048:	i32.eqz
0049:	br_if L0119
@b2:
; narrow.py:18
0052:	local.get 0x02
0054:	ref.test 0x0000
0057:	local.get 0x01
0059:	ref.test 0x0000
0062:	i32.and
0063:	i32.eqz
0064:	br_if L0134
0067:	local.get 0x02
0069:	ref.cast 0x0000
0072:	local.get 0x01
0074:	ref.cast 0x0000
0077:	i64.add_ovf_s
0078:	br_if L0133
L0081:
0081:	local.set 0x03
@b3:
0083:	local.get 0x01
0085:	ref.test 0x0000
0088:	i32.eqz
0089:	br_if L0146
0092:	local.get 0x01
0094:	ref.cast 0x0000
0097:	i64.const 0x0000000000000001
0106:	i64.add_ovf_s
0107:	br_if L0145
L0110:
0110:	local.set 0x01
0112:	local.get 0x03
0114:	local.set 0x02
0116:	br L0022
@b4:
@b5:
L0119:
; narrow.py:19
0119:	local.get 0x02
0121:	return
L0122:
; narrow.py:17
0122:	local.get 0x01
0124:	local.get 0x00
0126:	const.get 0x000A
0129:	call
0130:	br L0048
L0133:
; narrow.py:18
0133:	drop
L0134:
0134:	local.get 0x02
0136:	local.get 0x01
0138:	const.get 0x000B
0141:	call
0142:	br L0081
L0145:
0145:	drop
L0146:
0146:	local.get 0x01
0148:	i64.const 0x0000000000000001
0157:	const.get 0x000B
0160:	call
0161:	br L0110

func __main__.arith
.local 0 i
.local 1 t
.local 3 t
@b0:
; narrow.py:24
0000:	i64.const 0x0000000000000000
0009:	i64.const 0x0000000000000008
0018:	i64.sub_ovf_s
0019:	br_if L0548
L0022:
0022:	local.set 0x00
0024:	i64.const 0x0000000000000000
0033:	local.set 0x01
@b1:
L0035:
0035:	local.get 0x00
0037:	ref.test 0x0000
0040:	i32.eqz
0041:	br_if L0565
0044:	local.get 0x00
0046:	ref.cast 0x0000
0049:	i64.const 0x0000000000000009
0058:	i64.lt_s
L0059:
0059:	i32.eqz
0060:	br_if L0545
@b2:
; narrow.py:25
0063:	local.get 0x00
0065:	ref.test 0x0000
0068:	i32.eqz
0069:	br_if L0583
0072:	local.get 0x00
0074:	ref.cast 0x0000
0077:	i64.const 0x0000000000000003
0086:	i64.div_s
0087:	local.set 0x05
0089:	local.get 0x00
0091:	ref.cast 0x0000
0094:	i64.const 0x0000000000000003
0103:	i64.rem_s
0104:	local.set 0x04
0106:	local.get 0x05
0108:	i64.const 0x0000000000000001
0117:	i64.sub
0118:	local.get 0x05
0120:	local.get 0x04
0122:	i64.const 0x0000000000000000
0131:	i64.lt_s
0132:	select
L0133:
0133:	local.set 0x02
0135:	local.get 0x00
0137:	ref.test 0x0000
0140:	i32.eqz
0141:	br_if L0601
0144:	local.get 0x00
0146:	ref.cast 0x0000
0149:	i64.const 0x0000000000000004
0158:	i64.rem_s
0159:	local.set 0x04
0161:	local.get 0x04
0163:	i64.const 0x0000000000000004
0172:	i64.add
0173:	local.get 0x04
0175:	local.get 0x04
0177:	i64.const 0x0000000000000000
0186:	i64.lt_s
0187:	select
L0188:
0188:	local.set 0x03
0190:	local.get 0x02
0192:	ref.test 0x0000
0195:	local.get 0x03
0197:	ref.test 0x0000
0200:	i32.and
0201:	i32.eqz
0202:	br_if L0620
0205:	local.get 0x02
0207:	ref.cast 0x0000
0210:	local.get 0x03
0212:	ref.cast 0x0000
0215:	i64.add_ovf_s
0216:	br_if L0619
L0219:
0219:	local.set 0x03
0221:	local.get 0x00
0223:	ref.test 0x0000
0226:	i32.eqz
0227:	br_if L0631
0230:	local.get 0x00
0232:	ref.cast 0x0000
0235:	i64.const 0x0000000000000002
0244:	i64.shl
0245:	local.set 0x04
0247:	local.get 0x04
0249:	i64.const 0x0000000000000002
0258:	i64.shr_s
0259:	local.get 0x00
0261:	ref.cast 0x0000
0264:	i64.eq
0265:	i32.eqz
0266:	br_if L0631
0269:	local.get 0x04
L0271:
0271:	local.set 0x02
0273:	local.get 0x03
0275:	ref.test 0x0000
0278:	local.get 0x02
0280:	ref.test 0x0000
0283:	i32.and
0284:	i32.eqz
0285:	br_if L0650
0288:	local.get 0x03
0290:	ref.cast 0x0000
0293:	local.get 0x02
0295:	ref.cast 0x0000
0298:	i64.add_ovf_s
0299:	br_if L0649
L0302:
0302:	local.set 0x02
0304:	local.get 0x00
0306:	ref.test 0x0000
0309:	i32.eqz
0310:	br_if L0661
0313:	local.get 0x00
0315:	ref.cast 0x0000
0318:	i64.const 0x0000000000000006
0327:	i64.and
L0328:
0328:	local.set 0x03
0330:	local.get 0x02
0332:	ref.test 0x0000
0335:	local.get 0x03
0337:	ref.test 0x0000
0340:	i32.and
0341:	i32.eqz
0342:	br_if L0680
0345:	local.get 0x02
0347:	ref.cast 0x0000
0350:	local.get 0x03
0352:	ref.cast 0x0000
0355:	i64.add_ovf_s
0356:	br_if L0679
L0359:
0359:	local.set 0x03
0361:	local.get 0x00
0363:	ref.test 0x0000
0366:	i32.eqz
0367:	br_if L0692
0370:	i64.const 0x0000000000000000
0379:	local.get 0x00
0381:	ref.cast 0x0000
0384:	i64.sub_ovf_s
0385:	br_if L0691
L0388:
0388:	local.set 0x02
0390:	local.get 0x03
0392:	ref.test 0x0000
0395:	local.get 0x02
0397:	ref.test 0x0000
0400:	i32.and
0401:	i32.eqz
0402:	br_if L0702
0405:	local.get 0x03
0407:	ref.cast 0x0000
0410:	local.get 0x02
0412:	ref.cast 0x0000
0415:	i64.sub_ovf_s
0416:	br_if L0701
L0419:
0419:	local.set 0x02
0421:	local.get 0x00
0423:	ref.test 0x0000
0426:	i32.eqz
0427:	br_if L0713
0430:	local.get 0x00
0432:	ref.cast 0x0000
0435:	i64.const 0xFFFFFFFFFFFFFFFF
0444:	i64.xor
L0445:
0445:	local.set 0x03
0447:	local.get 0x02
0449:	ref.test 0x0000
0452:	local.get 0x03
0454:	ref.test 0x0000
0457:	i32.and
0458:	i32.eqz
0459:	br_if L0723
0462:	local.get 0x02
0464:	ref.cast 0x0000
0467:	local.get 0x03
0469:	ref.cast 0x0000
0472:	i64.add_ovf_s
0473:	br_if L0722
L0476:
0476:	local.set 0x03
0478:	local.get 0x01
0480:	ref.test 0x0000
0483:	local.get 0x03
0485:	ref.test 0x0000
0488:	i32.and
0489:	i32.eqz
0490:	br_if L0735
0493:	local.get 0x01
0495:	ref.cast 0x0000
0498:	local.get 0x03
0500:	ref.cast 0x0000
0503:	i64.add_ovf_s
0504:	br_if L0734
L0507:
0507:	local.set 0x03
@b3:
0509:	local.get 0x00
0511:	ref.test 0x0000
0514:	i32.eqz
0515:	br_if L0747
0518:	local.get 0x00
0520:	ref.cast 0x0000
0523:	i64.const 0x0000000000000001
0532:	i64.add_ovf_s
0533:	br_if L0746
L0536:
0536:	local.set 0x00
0538:	local.get 0x03
0540:	local.set 0x01
0542:	br L0035
@b4:
@b5:
L0545:
; narrow.py:26
0545:	local.get 0x01
0547:	return
L0548:
; narrow.py:24
0548:	drop
0549:	i64.const 0x0000000000000008
0558:	const.get 0x000D
0561:	call
0562:	br L0022
L0565:
0565:	local.get 0x00
0567:	i64.const 0x0000000000000009
0576:	const.get 0x000A
0579:	call
0580:	br L0059
L0583:
; narrow.py:25
0583:	local.get 0x00
0585:	i64.const 0x0000000000000003
0594:	const.get 0x000E
0597:	call
0598:	br L0133
L0601:
0601:	local.get 0x00
0603:	i64.const 0x0000000000000004
0612:	const.get 0x000F
0615:	call
0616:	br L0188
L0619:
0619:	drop
L0620:
0620:	local.get 0x02
0622:	local.get 0x03
0624:	const.get 0x000B
0627:	call
0628:	br L0219
L0631:
0631:	local.get 0x00
0633:	i64.const 0x0000000000000002
0642:	const.get 0x0010
0645:	call
0646:	br L0271
L0649:
0649:	drop
L0650:
0650:	local.get 0x03
0652:	local.get 0x02
0654:	const.get 0x000B
0657:	call
0658:	br L0302
L0661:
0661:	local.get 0x00
0663:	i64.const 0x0000000000000006
0672:	const.get 0x0011
0675:	call
0676:	br L0328
L0679:
0679:	drop
L0680:
0680:	local.get 0x02
0682:	local.get 0x03
0684:	const.get 0x000B
0687:	call
0688:	br L0359
L0691:
0691:	drop
L0692:
0692:	local.get 0x00
0694:	const.get 0x000D
0697:	call
0698:	br L0388
L0701:
0701:	drop
L0702:
0702:	local.get 0x03
0704:	local.get 0x02
0706:	const.get 0x0012
0709:	call
0710:	br L0419
L0713:
0713:	local.get 0x00
0715:	const.get 0x0013
0718:	call
0719:	br L0445
L0722:
0722:	drop
L0723:
0723:	local.get 0x02
0725:	local.get 0x03
0727:	const.get 0x000B
0730:	call
0731:	br L0476
L0734:
0734:	drop
L0735:
0735:	local.get 0x01
0737:	local.get 0x03
0739:	const.get 0x000B
0742:	call
0743:	br L0507
L0746:
0746:	drop
L0747:
0747:	local.get 0x00
0749:	i64.const 0x0000000000000001
0758:	const.get 0x000B
0761:	call
0762:	br L0536
; O2
func __main__.<module>
; narrow.py:0
0000:	global.get 0x0000
0003:	local.tee 0x00
0005:	const.get 0x000C
0008:	i32.ne
0009:	br_if L0113
0012:	const.get 0x000D
0015:	global.set 0x0000
0018:	const.get 0x0000
0021:	global.set 0x0001
0024:	const.get 0x0001
0027:	global.set 0x0002
; narrow.py:29
0030:	const.get 0x0002
0033:	call
0034:	local.set 0x01
0036:	const.get 0x0003
0039:	call
0040:	local.set 0x02
0042:	i64.const 0x0000000000000005
0051:	const.get 0x0004
0054:	call
0055:	local.set 0x03
0057:	const.get 0x0005
0060:	call
0061:	local.set 0x04
0063:	local.get 0x01
0065:	const.get 0x0006
0068:	call
0069:	const.get 0x0007
0072:	string.concat
0073:	local.get 0x02
0075:	const.get 0x0006
0078:	call
0079:	string.concat
0080:	const.get 0x0007
0083:	string.concat
0084:	local.get 0x03
0086:	const.get 0x0006
0089:	call
0090:	string.concat
0091:	const.get 0x0007
0094:	string.concat
0095:	local.get 0x04
0097:	const.get 0x0006
0100:	call
0101:	string.concat
0102:	const.get 0x0008
0105:	string.concat
0106:	const.get 0x0009
0109:	call
0110:	br L0113
L0113:

func __main__.count
; narrow.py:3
0000:	i32.const 0x00000000
0005:	i64.const 0x0000000000000000
0014:	local.set 0x01
0016:	local.set 0x00
L0018:
0018:	local.get 0x00
0020:	i32.const 0x0000000A
0025:	i32.lt_s
0026:	i32.eqz
0027:	br_if L0077
; narrow.py:0
0030:	local.get 0x00
0032:	i32.to_i64_s
0033:	local.set 0x02
; narrow.py:4
0035:	local.get 0x01
0037:	ref.test 0x0000
0040:	i32.eqz
0041:	br_if L0081
0044:	local.get 0x01
0046:	ref.cast 0x0000
0049:	local.get 0x02
0051:	ref.cast 0x0000
0054:	i64.add_ovf_s
0055:	br_if L0080
L0058:
0058:	local.set 0x02
0060:	local.get 0x00
0062:	i32.const 0x00000001
0067:	i32.add
0068:	local.get 0x02
0070:	local.set 0x01
0072:	local.set 0x00
0074:	br L0018
L0077:
; narrow.py:5
0077:	local.get 0x01
0079:	return
L0080:
; narrow.py:4
0080:	drop
L0081:
0081:	local.get 0x01
0083:	local.get 0x02
0085:	const.get 0x000A
0088:	call
0089:	br L0058

func __main__.last
; narrow.py:10
0000:	i32.const 0x00000000
0005:	local.set 0x01
0007:	i32.const 0x00000000
0012:	local.set 0x00
L0014:
0014:	local.get 0x00
0016:	i32.const 0x0000000A
0021:	i32.lt_s
0022:	const.get 0x000C
0025:	i32.eq
0026:	br_if L0059
; narrow.py:11
0029:	local.get 0x00
0031:	local.get 0x00
0033:	i32.mul
0034:	i32.const 0x00000003
0039:	i32.add
0040:	local.set 0x02
0042:	local.get 0x00
0044:	i32.const 0x00000001
0049:	i32.add
0050:	local.get 0x02
0052:	local.set 0x01
0054:	local.set 0x00
0056:	br L0014
L0059:
; narrow.py:0
0059:	local.get 0x01
0061:	i32.to_i64_s
0062:	local.tee 0x03
; narrow.py:12
0064:	return

func __main__.index
; narrow.py:0
0000:	local.get 0x00
0002:	ref.test 0x0000
0005:	i32.eqz
0006:	br_if L0156
0009:	local.get 0x00
0011:	ref.cast 0x0000
0014:	local.set 0x05
0016:	i64.const 0x4000000000000000
0025:	local.get 0x05
0027:	local.get 0x05
0029:	i64.const 0x4000000000000000
0038:	i64.gt_s
0039:	select
0040:	local.set 0x05
0042:	i64.const 0xC000000000000000
0051:	local.get 0x05
0053:	local.get 0x05
0055:	i64.const 0xC000000000000000
0064:	i64.lt_s
0065:	select
0066:	local.set 0x05
0068:	local.get 0x05
L0070:
0070:	local.set 0x01
; narrow.py:17
0072:	i64.const 0x0000000000000000
0081:	i64.const 0x0000000000000000
0090:	local.set 0x03
0092:	local.set 0x02
L0094:
0094:	local.get 0x02
0096:	local.get 0x01
0098:	i64.lt_s
0099:	i32.eqz
0100:	br_if L0153
; narrow.py:0
0103:	local.get 0x02
0105:	local.set 0x04
; narrow.py:18
0107:	local.get 0x03
0109:	ref.test 0x0000
0112:	i32.eqz
0113:	br_if L0169
0116:	local.get 0x03
0118:	ref.cast 0x0000
0121:	local.get 0x04
0123:	ref.cast 0x0000
0126:	i64.add_ovf_s
0127:	br_if L0168
L0130:
0130:	local.set 0x04
0132:	local.get 0x02
0134:	i64.const 0x0000000000000001
0143:	i64.add
0144:	local.get 0x04
0146:	local.set 0x03
0148:	local.set 0x02
0150:	br L0094
L0153:
; narrow.py:19
0153:	local.get 0x03
0155:	return
L0156:
; narrow.py:0
0156:	local.get 0x00
0158:	const.get 0x000B
0161:	call
0162:	ref.cast 0x0000
0165:	br L0070
L0168:
; narrow.py:18
0168:	drop
L0169:
0169:	local.get 0x03
0171:	local.get 0x04
0173:	const.get 0x000A
0176:	call
0177:	br L0130

func __main__.arith
; narrow.py:24
0000:	i32.const 0x00000000
0005:	i32.const 0x00000008
0010:	i32.sub
0011:	i64.const 0x0000000000000000
0020:	local.set 0x01
0022:	local.set 0x00
L0024:
0024:	local.get 0x00
0026:	i32.const 0x00000009
0031:	i32.lt_s
0032:	i32.eqz
0033:	br_if L0206
; narrow.py:25
0036:	local.get 0x00
0038:	i32.const 0x00000003
0043:	i32.rem_s
0044:	local.set 0x07
0046:	local.get 0x00
0048:	i32.const 0x00000003
0053:	i32.div_s
0054:	local.set 0x08
0056:	local.get 0x08
0058:	i32.const 0x00000001
0063:	i32.sub
0064:	local.get 0x08
0066:	local.get 0x07
0068:	i32.const 0x00000000
0073:	i32.lt_s
0074:	select
0075:	local.set 0x02
0077:	local.get 0x00
0079:	i32.const 0x00000004
0084:	i32.rem_s
0085:	local.set 0x07
0087:	local.get 0x07
0089:	i32.const 0x00000004
0094:	i32.add
0095:	local.get 0x07
0097:	local.get 0x07
0099:	i32.const 0x00000000
0104:	i32.lt_s
0105:	select
0106:	local.set 0x03
0108:	local.get 0x00
0110:	i32.const 0x00000002
0115:	i32.shl
0116:	local.set 0x04
0118:	local.get 0x00
0120:	i32.const 0xFFFFFFFF
0125:	i32.xor
0126:	local.set 0x05
0128:	local.get 0x02
0130:	local.get 0x03
0132:	i32.add
0133:	local.get 0x04
0135:	i32.add
0136:	local.get 0x00
0138:	i32.const 0x00000006
0143:	i32.and
0144:	i32.add
0145:	i32.const 0x00000000
0150:	local.get 0x00
0152:	i32.sub
0153:	i32.sub
0154:	local.get 0x05
0156:	i32.add
0157:	local.set 0x05
; narrow.py:0
0159:	local.get 0x05
0161:	i32.to_i64_s
0162:	local.set 0x06
; narrow.py:25
0164:	local.get 0x01
0166:	ref.test 0x0000
0169:	i32.eqz
0170:	br_if L0210
0173:	local.get 0x01
0175:	ref.cast 0x0000
0178:	local.get 0x06
0180:	ref.cast 0x0000
0183:	i64.add_ovf_s
0184:	br_if L0209
L0187:
0187:	local.set 0x06
0189:	local.get 0x00
0191:	i32.const 0x00000001
0196:	i32.add
0197:	local.get 0x06
0199:	local.set 0x01
0201:	local.set 0x00
0203:	br L0024
L0206:
; narrow.py:26
0206:	local.get 0x01
0208:	return
L0209:
; narrow.py:25
0209:	drop
L0210:
0210:	local.get 0x01
0212:	local.get 0x06
0214:	const.get 0x000A
0217:	call
0218:	br L0187
